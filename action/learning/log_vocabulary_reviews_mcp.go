package learning

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
	"personal/gateways"
	"personal/util"
)

var LogVocabularyReviewsMCPDefinition = mcp.Tool{
	Name:        "log_vocabulary_reviews",
	Annotations: &mcp.ToolAnnotations{Title: "Log word review scores"},
	Description: `Record word scores 1-5 given by you, 1-100 entries. All or nothing.

Each entry has a score and exactly one of:
- word_id: an indirect review, for a word the user used in an exercise answer, found at the weekly analysis. Creates a scored review dated today with mode exercise; pending reviews of the word are untouched
- review_id: the result of a planned spelling review that is due, written on paper and checked from the user's photo. Find it with list_vocabulary_reviews (pending true), score only the words on the photo

Both move the word's mastery. Score a word from a photo as the web does, against the term with its article:
- 5: same as the term (any one of its forms, e.g. η μητέρα or η μαμά)
- 4: differs only in letter case
- 3: right letters but the accent or the article wrong or missing; right by ear but spelled with another letter of the same sound (η/ι/υ/ει/οι, ο/ω, ε/αι); or one typo in a word of 4+ letters
- 2: left empty
- 1: anything else`,
}

type LogVocabularyReviewEntry struct {
	WordID   int64 `json:"word_id,omitempty" jsonschema:"Word ID, for a word used in an exercise answer; not together with review_id"`
	ReviewID int64 `json:"review_id,omitempty" jsonschema:"Due spelling review ID, for a word written on paper; not together with word_id"`
	Score    int   `json:"score" jsonschema:"1-5"`
}

type LogVocabularyReviewsInput struct {
	Entries []LogVocabularyReviewEntry `json:"entries" jsonschema:"1-100 entries"`
}

type LogVocabularyReviewsOutput struct {
	Reviews []ReviewResult `json:"reviews" jsonschema:"Scored reviews"`
}

func LogVocabularyReviews(ctx context.Context, _ *mcp.CallToolRequest, input LogVocabularyReviewsInput) (*mcp.CallToolResult, LogVocabularyReviewsOutput, error) {
	db, userID, err := dbAndUser(ctx)
	if err != nil {
		return nil, LogVocabularyReviewsOutput{}, err
	}

	if len(input.Entries) == 0 || len(input.Entries) > maxReviewBatch {
		return nil, LogVocabularyReviewsOutput{}, fmt.Errorf("entries must have 1-%d entries", maxReviewBatch)
	}

	now := time.Now()
	// The stored precision, so that the reviews written here can be read back by it.
	reviewedAt := now.UTC().Truncate(time.Microsecond)
	var wordIDs, reviewIDs []int64
	var indirect []domain.VocabularyReview
	var results []domain.VocabularyReviewResult
	for i, e := range input.Entries {
		if (e.WordID == 0) == (e.ReviewID == 0) {
			return nil, LogVocabularyReviewsOutput{}, fmt.Errorf("entry %d: exactly one of word_id and review_id is required", i+1)
		}
		if !validScore(e.Score) {
			return nil, LogVocabularyReviewsOutput{}, fmt.Errorf("entry %d: score must be 1-5", i+1)
		}
		if e.WordID != 0 {
			wordIDs = append(wordIDs, e.WordID)
			indirect = append(indirect, domain.VocabularyReview{
				UserID:       userID,
				VocabularyID: e.WordID,
				PlannedFor:   today(now),
				Score:        util.Ptr(e.Score),
				Mode:         util.Ptr(domain.ReviewModeExercise),
				ReviewedAt:   &reviewedAt,
			})
			continue
		}
		if slices.Contains(reviewIDs, e.ReviewID) {
			return nil, LogVocabularyReviewsOutput{}, fmt.Errorf("review %d is repeated in the call", e.ReviewID)
		}
		reviewIDs = append(reviewIDs, e.ReviewID)
		results = append(results, domain.VocabularyReviewResult{
			ReviewID:   e.ReviewID,
			Score:      e.Score,
			Mode:       domain.ReviewModeSpelling,
			ReviewedAt: reviewedAt,
		})
	}
	if len(wordIDs) > 0 {
		if _, err := loadWords(ctx, db, userID, wordIDs, now); err != nil {
			return nil, LogVocabularyReviewsOutput{}, err
		}
	}
	if err := checkDueSpellingReviews(ctx, db, userID, reviewIDs, now); err != nil {
		return nil, LogVocabularyReviewsOutput{}, err
	}

	if err := db.LogVocabularyReviews(ctx, userID, indirect, results); err != nil {
		return nil, LogVocabularyReviewsOutput{}, fmt.Errorf("failed to log reviews: %w", err)
	}

	logged, err := db.ListVocabularyReviews(ctx, domain.VocabularyReviewFilter{
		UserID:       userID,
		ReviewedFrom: &reviewedAt,
		ReviewedTo:   util.Ptr(reviewedAt.Add(time.Microsecond)),
	})
	if err != nil {
		return nil, LogVocabularyReviewsOutput{}, fmt.Errorf("failed to load logged reviews: %w", err)
	}

	return nil, LogVocabularyReviewsOutput{Reviews: reviewsToResults(logged)}, nil
}

// checkDueSpellingReviews fails unless every review is the user's pending spelling review whose day has come.
func checkDueSpellingReviews(ctx context.Context, db gateways.DB, userID int64, reviewIDs []int64, now time.Time) error {
	if len(reviewIDs) == 0 {
		return nil
	}
	reviews, err := db.ListVocabularyReviews(ctx, domain.VocabularyReviewFilter{UserID: userID, IDs: reviewIDs})
	if err != nil {
		return fmt.Errorf("database error: %w", err)
	}
	byID := make(map[int64]domain.VocabularyReview, len(reviews))
	for _, r := range reviews {
		byID[r.ID] = r
	}
	for _, id := range reviewIDs {
		r, ok := byID[id]
		switch {
		case !ok:
			return fmt.Errorf("vocabulary review %d not found", id)
		case r.Mode == nil || *r.Mode != domain.ReviewModeSpelling:
			return fmt.Errorf("review %d (%s) is not a spelling review", id, r.Term)
		case r.Score != nil:
			return fmt.Errorf("review %d (%s) already has a result", id, r.Term)
		case r.PlannedFor.After(now):
			return fmt.Errorf("review %d (%s) is not due yet", id, r.Term)
		}
	}
	return nil
}
