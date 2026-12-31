package learning

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
	"personal/util"
)

var PlanVocabularyMCPDefinition = mcp.Tool{
	Name:        "plan_vocabulary",
	Annotations: &mcp.ToolAnnotations{Title: "Plan word reviews"},
	Description: `Plan word reviews for the coming days, both first contact and repetition, choosing the mode of each. The user does them on the web in one queue and never picks a mode. Fill the word's card first with fill_vocabulary_cards. All or nothing.

Each entry:
- word_id: required
- reviews: required, 1+ of:
  - date: YYYY-MM-DD (Asia/Nicosia), today or later; one pending review per date
  - mode: from easiest to hardest
    - flashcard: sees the term, opens the word card, then says whether they remembered it; first contact with a word
    - write_translation: sees the term, types the translation
    - syllables: sees the translation, picks the article, assembles the word and marks the stress; the word must have a syllable set
    - spelling: sees the translation, writes the term with its article, on the web or on paper; paper is scored from a photo with log_vocabulary_reviews (review_id)

A word that already has a pending review on that day fails the call. Replan missed reviews, or change the mode of a pending one, with cancel_vocabulary_reviews first. Fill-the-gap practice is a learning exercise in chat instead, scored with log_vocabulary_reviews (word_id).`,
}

type PlannedReviewInput struct {
	Date string `json:"date" jsonschema:"Day YYYY-MM-DD, today or later"`
	Mode string `json:"mode" jsonschema:"flashcard, write_translation, syllables or spelling"`
}

type PlanVocabularyEntry struct {
	WordID  int64                `json:"word_id" jsonschema:"Word ID"`
	Reviews []PlannedReviewInput `json:"reviews" jsonschema:"Reviews to plan, one per day"`
}

type PlanVocabularyInput struct {
	Entries []PlanVocabularyEntry `json:"entries" jsonschema:"1-100 entries"`
}

type PlanVocabularyOutput struct {
	Reviews []ReviewResult `json:"reviews" jsonschema:"Created pending reviews"`
}

func PlanVocabulary(ctx context.Context, _ *mcp.CallToolRequest, input PlanVocabularyInput) (*mcp.CallToolResult, PlanVocabularyOutput, error) {
	db, userID, err := dbAndUser(ctx)
	if err != nil {
		return nil, PlanVocabularyOutput{}, err
	}

	if len(input.Entries) == 0 || len(input.Entries) > maxReviewBatch {
		return nil, PlanVocabularyOutput{}, fmt.Errorf("entries must have 1-%d entries", maxReviewBatch)
	}

	now := time.Now()
	wordIDs := make([]int64, 0, len(input.Entries))
	for _, e := range input.Entries {
		wordIDs = append(wordIDs, e.WordID)
	}
	words, err := loadWords(ctx, db, userID, wordIDs, now)
	if err != nil {
		return nil, PlanVocabularyOutput{}, err
	}

	// pendingDays holds every day a word has a pending review on, already stored or planned in this call.
	pendingDays := make(map[int64]map[string]bool)
	var reviews []domain.VocabularyReview
	for _, e := range input.Entries {
		if len(e.Reviews) == 0 {
			return nil, PlanVocabularyOutput{}, fmt.Errorf("word %d: reviews cannot be empty", e.WordID)
		}

		days, ok := pendingDays[e.WordID]
		if !ok {
			days = make(map[string]bool)
			pending, err := db.ListVocabularyReviews(ctx, domain.VocabularyReviewFilter{
				UserID:       userID,
				VocabularyID: util.Ptr(e.WordID),
				Pending:      util.Ptr(true),
			})
			if err != nil {
				return nil, PlanVocabularyOutput{}, fmt.Errorf("database error: %w", err)
			}
			for _, r := range pending {
				days[formatDay(r.PlannedFor)] = true
			}
			pendingDays[e.WordID] = days
		}

		for _, r := range e.Reviews {
			mode := domain.VocabularyReviewMode(r.Mode)
			if !slices.Contains(domain.PlannedReviewModes, mode) {
				return nil, PlanVocabularyOutput{}, fmt.Errorf("word %d: invalid mode %q, expected flashcard, write_translation, syllables or spelling", e.WordID, r.Mode)
			}
			if mode == domain.ReviewModeSyllables && len(words[e.WordID].Syllables) == 0 {
				return nil, PlanVocabularyOutput{}, fmt.Errorf("word %d (%s) has no syllables, add them with fill_vocabulary_cards", e.WordID, words[e.WordID].Term)
			}
			day, err := parseFutureDay("review date", r.Date, now)
			if err != nil {
				return nil, PlanVocabularyOutput{}, fmt.Errorf("word %d: %w", e.WordID, err)
			}
			key := formatDay(day)
			if days[key] {
				return nil, PlanVocabularyOutput{}, fmt.Errorf("word %d (%s) already has a pending review on %s", e.WordID, words[e.WordID].Term, key)
			}
			days[key] = true
			reviews = append(reviews, domain.VocabularyReview{UserID: userID, VocabularyID: e.WordID, PlannedFor: day, Mode: &mode})
		}
	}

	ids, err := db.CreateVocabularyReviews(ctx, reviews)
	if err != nil {
		return nil, PlanVocabularyOutput{}, fmt.Errorf("failed to plan reviews: %w", err)
	}

	created, err := db.ListVocabularyReviews(ctx, domain.VocabularyReviewFilter{UserID: userID, IDs: ids, Pending: util.Ptr(true)})
	if err != nil {
		return nil, PlanVocabularyOutput{}, fmt.Errorf("failed to load planned reviews: %w", err)
	}

	return nil, PlanVocabularyOutput{Reviews: reviewsToResults(created)}, nil
}
