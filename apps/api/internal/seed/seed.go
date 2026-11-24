// Package seed loads the hand-authored starter bank.
//
// It exists so the game is playable the moment the stack comes up, before the
// AI pipeline has produced anything. Seed rows are marked source='seed' so they
// can always be told apart from generated ones.
package seed

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
)

//go:embed seed.json
var seedJSON []byte

type file struct {
	Categories []category `json:"categories"`
}

type category struct {
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	Tagline   string     `json:"tagline"`
	Icon      string     `json:"icon"`
	Accent    string     `json:"accent"`
	SortOrder int        `json:"sort_order"`
	Questions []question `json:"questions"`
}

type question struct {
	Prompt     string   `json:"prompt"`
	Difficulty string   `json:"difficulty"`
	Answers    []answer `json:"answers"`
}

type answer struct {
	Text       string   `json:"text"`
	PanelCount int      `json:"panel_count"`
	Aliases    []string `json:"aliases"`
}

type Report struct {
	Categories     int
	QuestionsAdded int
	Skipped        int
}

// Load puts the starter bank in the database, and is safe to run on every boot.
//
// The bank belongs to the back office once it is loaded. Load therefore only ever
// ADDS: a category that exists is left exactly as an editor has it (renamed,
// recoloured, hidden or reordered), and a question is inserted only if this
// starter question was never loaded before. "Never loaded before" is decided by
// seed_key, which stays with the row however it is edited, moved or archived, and
// not by comparing wording, which an editor who corrects a typo would defeat: the
// original would come back beside the fix on the next restart.
func Load(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) (Report, error) {
	var f file
	if err := json.Unmarshal(seedJSON, &f); err != nil {
		return Report{}, fmt.Errorf("parse seed.json: %w", err)
	}

	var rep Report
	for _, c := range f.Categories {
		var categoryID string
		err := pool.QueryRow(ctx, `
			INSERT INTO categories (slug, name, tagline, icon, accent, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (slug) DO NOTHING
			RETURNING id`,
			c.Slug, c.Name, c.Tagline, c.Icon, c.Accent, c.SortOrder).Scan(&categoryID)
		if err == pgx.ErrNoRows {
			err = pool.QueryRow(ctx, `SELECT id FROM categories WHERE slug = $1`, c.Slug).Scan(&categoryID)
		}
		if err != nil {
			return rep, fmt.Errorf("category %s: %w", c.Slug, err)
		}
		rep.Categories++

		for _, q := range c.Questions {
			total := 0
			for _, a := range q.Answers {
				total += a.PanelCount
			}
			if total == 0 {
				rep.Skipped++
				continue
			}

			err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				var questionID string
				norm := editorial.Normalize(q.Prompt)
				// panel_size 100 reads as "we asked 100 people", so a board
				// answer's points state how many of them said it.
				//
				// Skipped when this starter question was loaded before (seed_key)
				// and, because no conflict target is named, when an editor has
				// since written the same wording themselves.
				err := tx.QueryRow(ctx, `
					INSERT INTO questions (category_id, prompt, prompt_norm, difficulty,
					                       status, source, panel_size, panel_coverage, quality_score, seed_key)
					SELECT $1, $2, $3, $4, 'approved', 'seed', 100, $5, 4.5, $6
					 WHERE NOT EXISTS (SELECT 1 FROM questions WHERE seed_key = $6)
					ON CONFLICT DO NOTHING
					RETURNING id`,
					categoryID, q.Prompt, norm, q.Difficulty,
					float64(total)/100.0, c.Slug+"|"+norm).Scan(&questionID)
				if err == pgx.ErrNoRows {
					rep.Skipped++
					return nil // already present
				}
				if err != nil {
					return err
				}

				for i, a := range q.Answers {
					if _, err := tx.Exec(ctx, `
						INSERT INTO answers (question_id, rank, text, points, panel_count, share, aliases)
						VALUES ($1, $2, $3, $4, $5, $6, $7)`,
						questionID, i+1, a.Text, a.PanelCount, a.PanelCount,
						float64(a.PanelCount)/100.0, a.Aliases); err != nil {
						return err
					}
				}
				rep.QuestionsAdded++
				return nil
			})
			if err != nil {
				return rep, fmt.Errorf("question %q: %w", q.Prompt, err)
			}
		}
	}

	log.Info("seed loaded",
		"categories", rep.Categories, "questionsAdded", rep.QuestionsAdded, "alreadyPresent", rep.Skipped)
	return rep, nil
}
