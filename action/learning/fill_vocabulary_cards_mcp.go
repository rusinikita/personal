package learning

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
)

var FillVocabularyCardsMCPDefinition = mcp.Tool{
	Name:        "fill_vocabulary_cards",
	Annotations: &mcp.ToolAnnotations{Title: "Fill word cards"},
	Description: `Fill the cards of 1-50 words before planning their reviews with plan_vocabulary. Only the provided fields change. All or nothing: an unknown or repeated word, an entry with no fields, or syllables the word cannot be assembled from fail the whole call.

Each entry has word_id and any of:
- hint: one line of two parts, see Hint below. "" clears it
- notes: breakdown of the word (root, ending, related words), shown only after the answer. Replaces the WHOLE text: read the current notes with list_vocabulary first and keep their first line, the one naming the set the word came from, then add the breakdown under it. "" clears them
- syllables: the exact set shown in the syllables mode, 2-20 items in display order. [] clears it

Hint: the whole line is shown on request before the answer, in every mode but flashcard, so one part must help in each direction and none may give the answer away. Two parts in this order, separated by " · ", each up to 10 words:
1. Meaning, for when the term is shown: a situation or description in the language of the translation, without the translation or words of the same root
2. Form, for when the translation is shown: the first letter or two of the term with a dash (a letter pair read as one sound counts as one), then what it sounds like or is related to, never the whole term. No natural likeness → only the first letters
- ο κήπος, сад → Место у дома, где растут деревья и цветы · κή-, звучит как начало «кипарис»
- κλείνω, закрывать → Делаю это с дверью, когда ухожу · κλ-, похоже на «клин»
- τους, их → Дом принадлежит Марии и Никосу · τ-, как του, но про нескольких

Syllables:
- Default: the word's own syllables plus 4 extra ones (similar in sound or from other words), all sorted alphabetically, lower case, without accents. E.g. η μητέρα → 3 own + 4 extra: ["δα", "μη", "μι", "ρα", "ρο", "τε", "τι"]
- The word is the first form of the term without its article: η μητέρα, η μαμά → μητερα; χοντρός, -ή, -ό → χοντρος. The article (ο, η, το) is asked separately, don't put it in the set
- Each item is used at most once: a syllable the word has twice must be in the set twice
- Deviate when syllables don't fit the word: a short word → letter pairs or single letters; a phrase → its words plus a few extra words; a word that is easily confused → whole variants to pick one from, e.g. ["αδελφη", "αδελφος", "αδερφος"]. The stress is not asked for a phrase or a whole variant`,
}

type VocabularyCardEntry struct {
	WordID    int64    `json:"word_id" jsonschema:"Word ID"`
	Hint      *string  `json:"hint,omitempty" jsonschema:"One line «meaning · form» that helps recall the word, without the term or its translation; empty string clears it"`
	Notes     *string  `json:"notes,omitempty" jsonschema:"New full text of the notes: keep the first line with the set name, add the breakdown under it; empty string clears them"`
	Syllables []string `json:"syllables,omitempty" jsonschema:"2-20 items in display order, no accents; empty list clears the set"`
}

type FillVocabularyCardsInput struct {
	Entries []VocabularyCardEntry `json:"entries" jsonschema:"1-50 entries"`
}

type FillVocabularyCardsOutput struct {
	Words []WordResult `json:"words" jsonschema:"Updated words, in input order"`
}

func FillVocabularyCards(ctx context.Context, _ *mcp.CallToolRequest, input FillVocabularyCardsInput) (*mcp.CallToolResult, FillVocabularyCardsOutput, error) {
	db, userID, err := dbAndUser(ctx)
	if err != nil {
		return nil, FillVocabularyCardsOutput{}, err
	}

	if len(input.Entries) == 0 || len(input.Entries) > maxCardBatch {
		return nil, FillVocabularyCardsOutput{}, fmt.Errorf("entries must have 1-%d entries", maxCardBatch)
	}

	now := time.Now()
	seen := make(map[int64]bool, len(input.Entries))
	wordIDs := make([]int64, len(input.Entries))
	for i, e := range input.Entries {
		if e.Hint == nil && e.Notes == nil && e.Syllables == nil {
			return nil, FillVocabularyCardsOutput{}, fmt.Errorf("word %d: at least one of hint, notes or syllables is required", e.WordID)
		}
		if seen[e.WordID] {
			return nil, FillVocabularyCardsOutput{}, fmt.Errorf("word %d is repeated in the call", e.WordID)
		}
		seen[e.WordID] = true
		wordIDs[i] = e.WordID
	}
	byID, err := loadWords(ctx, db, userID, wordIDs, now)
	if err != nil {
		return nil, FillVocabularyCardsOutput{}, err
	}

	words := make([]domain.VocabularyWord, len(input.Entries))
	for i, e := range input.Entries {
		words[i] = byID[e.WordID]
		if err := applyWordChanges(ctx, db, userID, &words[i], wordChanges{Hint: e.Hint, Notes: e.Notes, Syllables: e.Syllables}); err != nil {
			return nil, FillVocabularyCardsOutput{}, fmt.Errorf("word %d: %w", e.WordID, err)
		}
	}

	if err := db.UpdateVocabulary(ctx, words); err != nil {
		return nil, FillVocabularyCardsOutput{}, fmt.Errorf("failed to update words: %w", err)
	}

	byID, err = loadWords(ctx, db, userID, wordIDs, now)
	if err != nil {
		return nil, FillVocabularyCardsOutput{}, err
	}
	for i, id := range wordIDs {
		words[i] = byID[id]
	}
	return nil, FillVocabularyCardsOutput{Words: wordsToResults(words)}, nil
}
