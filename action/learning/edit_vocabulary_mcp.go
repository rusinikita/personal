package learning

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var EditVocabularyMCPDefinition = mcp.Tool{
	Name:        "edit_vocabulary",
	Annotations: &mcp.ToolAnnotations{Title: "Edit a word"},
	Description: `Partial update of a word: only the provided fields change, at least one is required. Reviews are untouched.

Inputs:
- word_id: required
- term: (optional) not empty, unique in the plan ignoring case. If the word has syllables the new term cannot be assembled from, pass new syllables or [] in the same call
- translation: (optional) not empty
- notes: (optional) replaces the whole text, "" clears them
- hint: (optional) one line «meaning · form», see fill_vocabulary_cards for the rule; "" clears it
- syllables: (optional) replaces the set, [] clears it; see fill_vocabulary_cards
- skill_id: (optional) a skill of the same plan; 0 clears it`,
}

type EditVocabularyInput struct {
	WordID      int64    `json:"word_id" jsonschema:"Word ID"`
	Term        *string  `json:"term,omitempty" jsonschema:"New term"`
	Translation *string  `json:"translation,omitempty" jsonschema:"New translation"`
	Notes       *string  `json:"notes,omitempty" jsonschema:"New notes; empty string clears them"`
	SkillID     *int64   `json:"skill_id,omitempty" jsonschema:"New skill of the same plan; 0 clears it"`
	Hint        *string  `json:"hint,omitempty" jsonschema:"New hint; empty string clears it"`
	Syllables   []string `json:"syllables,omitempty" jsonschema:"New syllable set, 2-20 items in display order; empty list clears it"`
}

type EditVocabularyOutput struct {
	Word WordResult `json:"word" jsonschema:"Updated word"`
}

func EditVocabulary(ctx context.Context, _ *mcp.CallToolRequest, input EditVocabularyInput) (*mcp.CallToolResult, EditVocabularyOutput, error) {
	db, userID, err := dbAndUser(ctx)
	if err != nil {
		return nil, EditVocabularyOutput{}, err
	}

	now := time.Now()
	word, err := loadWord(ctx, db, userID, input.WordID, now)
	if err != nil {
		return nil, EditVocabularyOutput{}, err
	}

	updated, err := editVocabulary(ctx, db, userID, word, wordChanges{
		Term:        input.Term,
		Translation: input.Translation,
		Notes:       input.Notes,
		SkillID:     input.SkillID,
		Hint:        input.Hint,
		Syllables:   input.Syllables,
	}, now)
	if err != nil {
		return nil, EditVocabularyOutput{}, err
	}

	return nil, EditVocabularyOutput{Word: wordToResult(*updated)}, nil
}
