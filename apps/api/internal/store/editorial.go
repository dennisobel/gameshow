package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
)

// The back office's view of the question bank. Players are never sent anything
// from this file: it shows editors everything, including what a board's
// answers are worth and how a question has performed.

var (
	// ErrNoCategory means a question named a category that does not exist.
	ErrNoCategory = errors.New("no such category")
	// ErrStale means someone else saved the question after the editor opened it.
	ErrStale = errors.New("question changed since it was opened")
)

type CategoryRef struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Accent string `json:"accent"`
}

type PersonRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type EditorAnswer struct {
	Text   string `json:"text"`
	Points int    `json:"points"`
}

type QuestionStats struct {
	// TimesAsked is how often a round was played with this question.
	TimesAsked int `json:"timesAsked"`
	// TimesSolved is how often one of those rounds was won by somebody.
	TimesSolved int `json:"timesSolved"`
	// TimesServed is how often it was drawn into a game, played or not.
	TimesServed int        `json:"timesServed"`
	LastAskedAt *time.Time `json:"lastAskedAt"`
}

// Evidence is what the AI pipeline recorded about a question it wrote. It is
// absent for a question a person wrote.
type Evidence struct {
	PanelSize    int            `json:"panelSize"`
	Coverage     float64        `json:"coverage"`
	Quality      float64        `json:"quality"`
	Judge        map[string]any `json:"judge"`
	GenerationID *string        `json:"generationId"`
}

// EditorQuestion is one question in full.
type EditorQuestion struct {
	ID         string         `json:"id"`
	Prompt     string         `json:"prompt"`
	Category   CategoryRef    `json:"category"`
	Region     string         `json:"region"`
	Difficulty string         `json:"difficulty"`
	Status     string         `json:"status"`
	Source     string         `json:"source"`
	Note       string         `json:"note"`
	Revision   int            `json:"revision"`
	Answers    []EditorAnswer `json:"answers"`
	Stats      QuestionStats  `json:"stats"`
	CreatedAt  time.Time      `json:"createdAt"`
	CreatedBy  *PersonRef     `json:"createdBy"`
	EditedAt   time.Time      `json:"editedAt"`
	EditedBy   *PersonRef     `json:"editedBy"`
	Evidence   *Evidence      `json:"evidence,omitempty"`
}

// EditorListItem is one row of the question list.
type EditorListItem struct {
	ID          string      `json:"id"`
	Prompt      string      `json:"prompt"`
	Category    CategoryRef `json:"category"`
	Region      string      `json:"region"`
	Difficulty  string      `json:"difficulty"`
	Status      string      `json:"status"`
	Source      string      `json:"source"`
	TimesAsked  int         `json:"timesAsked"`
	TimesSolved int         `json:"timesSolved"`
	LastAskedAt *time.Time  `json:"lastAskedAt"`
	AnswerCount int         `json:"answerCount"`
	TopAnswer   string      `json:"topAnswer"`
	CreatedAt   time.Time   `json:"createdAt"`
	EditedAt    time.Time   `json:"editedAt"`
	EditedBy    string      `json:"editedBy"`
}

// QuestionPage is one page of the list, with the figures the filters need.
type QuestionPage struct {
	// Total is how many questions match every filter, across all pages.
	Total int `json:"total"`
	// Counts is how many match every filter except status, by status, so the
	// status tabs can say what is behind them.
	Counts map[string]int   `json:"counts"`
	Items  []EditorListItem `json:"items"`
}

// QuestionFilter narrows and orders the list. Every field is optional.
type QuestionFilter struct {
	Statuses []string
	Category string // a category slug
	Region   string // "global" or a country code
	Source   string // seed, ai or human
	// Usage is one of: fresh (never asked), recent (asked in the last 14 days),
	// idle (asked before, but not in the last 30 days).
	Usage  string
	Search string
	// Sort is one of: edited, created, asked, last_asked, prompt.
	Sort   string
	Desc   bool
	Limit  int
	Offset int
}

// sortColumns is the only way a sort reaches the SQL: the key is checked against
// this list, never pasted into the query.
var sortColumns = map[string]string{
	"edited":     "q.edited_at",
	"created":    "q.created_at",
	"asked":      "q.times_asked",
	"last_asked": "q.last_asked_at",
	"prompt":     "q.prompt_norm",
}

func (f QuestionFilter) where(withStatus bool) (string, []any) {
	var conds []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}

	if withStatus && len(f.Statuses) > 0 {
		conds = append(conds, "q.status::text = ANY("+arg(f.Statuses)+")")
	}
	if f.Category != "" {
		conds = append(conds, "c.slug = "+arg(f.Category))
	}
	if f.Region != "" {
		conds = append(conds, "q.region = "+arg(f.Region))
	}
	if f.Source != "" {
		conds = append(conds, "q.source::text = "+arg(f.Source))
	}
	switch f.Usage {
	case "fresh":
		conds = append(conds, "q.times_asked = 0")
	case "recent":
		conds = append(conds, "q.last_asked_at >= now() - interval '14 days'")
	case "idle":
		conds = append(conds, "q.times_asked > 0 AND q.last_asked_at < now() - interval '30 days'")
	}
	if term := strings.ToLower(editorial.Tidy(f.Search)); term != "" {
		// strpos, not LIKE: nothing the editor types can be a wildcard.
		p := arg(term)
		conds = append(conds, "(strpos(lower(q.prompt), "+p+") > 0 OR EXISTS ("+
			"SELECT 1 FROM answers a WHERE a.question_id = q.id AND strpos(lower(a.text), "+p+") > 0))")
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// ListQuestions returns one page of the bank for the back office.
func (s *Store) ListQuestions(ctx context.Context, f QuestionFilter) (QuestionPage, error) {
	page := QuestionPage{Counts: map[string]int{}, Items: []EditorListItem{}}

	// Counts per status, ignoring the status filter itself.
	where, args := f.where(false)
	rows, err := s.pool.Query(ctx, `
		SELECT q.status::text, count(*)
		  FROM questions q JOIN categories c ON c.id = q.category_id`+where+`
		 GROUP BY 1`, args...)
	if err != nil {
		return page, err
	}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			rows.Close()
			return page, err
		}
		page.Counts[status] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return page, err
	}

	where, args = f.where(true)
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM questions q JOIN categories c ON c.id = q.category_id`+where, args...).
		Scan(&page.Total); err != nil {
		return page, err
	}

	col, ok := sortColumns[f.Sort]
	if !ok {
		col = sortColumns["edited"]
	}
	dir := "ASC NULLS FIRST" // oldest first, and "never asked" before "asked long ago"
	if f.Desc {
		dir = "DESC NULLS LAST"
	}
	limit := f.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	args = append(args, limit, max(f.Offset, 0))
	rows, err = s.pool.Query(ctx, `
		SELECT q.id, q.prompt, c.slug::text, c.name, c.accent, q.region, q.difficulty,
		       q.status::text, q.source::text, q.times_asked, q.times_solved, q.last_asked_at,
		       (SELECT count(*) FROM answers a WHERE a.question_id = q.id),
		       COALESCE((SELECT a.text FROM answers a WHERE a.question_id = q.id ORDER BY a.rank LIMIT 1), ''),
		       q.created_at, q.edited_at, COALESCE(eu.display_name, '')
		  FROM questions q
		  JOIN categories c ON c.id = q.category_id
		  LEFT JOIN users eu ON eu.id = q.updated_by`+where+`
		 ORDER BY `+col+` `+dir+`, q.id
		 LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var it EditorListItem
		if err := rows.Scan(&it.ID, &it.Prompt, &it.Category.Slug, &it.Category.Name, &it.Category.Accent,
			&it.Region, &it.Difficulty, &it.Status, &it.Source, &it.TimesAsked, &it.TimesSolved,
			&it.LastAskedAt, &it.AnswerCount, &it.TopAnswer, &it.CreatedAt, &it.EditedAt, &it.EditedBy); err != nil {
			return page, err
		}
		page.Items = append(page.Items, it)
	}
	return page, rows.Err()
}

func person(id *string, name *string) *PersonRef {
	if id == nil {
		return nil
	}
	n := ""
	if name != nil {
		n = *name
	}
	return &PersonRef{ID: *id, Name: n}
}

// EditorQuestionByID loads one question in full.
func (s *Store) EditorQuestionByID(ctx context.Context, id string) (EditorQuestion, error) {
	var q EditorQuestion
	var createdBy, createdName, editedBy, editedName *string
	var judge []byte
	var panelSize int
	var coverage, quality float64
	var generationID *string
	err := s.pool.QueryRow(ctx, `
		SELECT q.id, q.prompt, c.slug::text, c.name, c.accent, q.region, q.difficulty,
		       q.status::text, q.source::text, q.review_note, q.revision,
		       q.times_asked, q.times_solved, q.times_served, q.last_asked_at,
		       q.created_at, q.created_by, cu.display_name,
		       q.edited_at, q.updated_by, eu.display_name,
		       q.panel_size, q.panel_coverage, q.quality_score, q.judge_scores, q.generation_id
		  FROM questions q
		  JOIN categories c ON c.id = q.category_id
		  LEFT JOIN users cu ON cu.id = q.created_by
		  LEFT JOIN users eu ON eu.id = q.updated_by
		 WHERE q.id = $1`, id).
		Scan(&q.ID, &q.Prompt, &q.Category.Slug, &q.Category.Name, &q.Category.Accent, &q.Region,
			&q.Difficulty, &q.Status, &q.Source, &q.Note, &q.Revision,
			&q.Stats.TimesAsked, &q.Stats.TimesSolved, &q.Stats.TimesServed, &q.Stats.LastAskedAt,
			&q.CreatedAt, &createdBy, &createdName, &q.EditedAt, &editedBy, &editedName,
			&panelSize, &coverage, &quality, &judge, &generationID)
	if err != nil {
		return q, translate(err)
	}
	q.CreatedBy = person(createdBy, createdName)
	q.EditedBy = person(editedBy, editedName)

	if q.Source == "ai" {
		ev := Evidence{PanelSize: panelSize, Coverage: coverage, Quality: quality, GenerationID: generationID}
		_ = json.Unmarshal(judge, &ev.Judge)
		q.Evidence = &ev
	}

	rows, err := s.pool.Query(ctx, `SELECT text, points FROM answers WHERE question_id = $1 ORDER BY rank`, id)
	if err != nil {
		return q, err
	}
	defer rows.Close()
	q.Answers = []EditorAnswer{}
	for rows.Next() {
		var a EditorAnswer
		if err := rows.Scan(&a.Text, &a.Points); err != nil {
			return q, err
		}
		q.Answers = append(q.Answers, a)
	}
	return q, rows.Err()
}

func categoryIDBySlug(ctx context.Context, tx pgx.Tx, slug string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id FROM categories WHERE slug = $1`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoCategory
	}
	return id, err
}

// humanQuality is what a question a person wrote and stands behind is scored,
// the same as the hand-written starter bank. The score orders the AI's review
// queue and picks its few-shot examples, so a person's questions rank high in
// both, as they should.
const humanQuality = 4.5

// CreateQuestion stores a question an editor wrote and returns its id.
//
// The question must already have passed editorial.Validate. A board of N people
// out of 100 is recorded the way the starter bank records it: the survey is 100
// people, each answer's panel count is its points.
func (s *Store) CreateQuestion(ctx context.Context, in editorial.QuestionInput, userID string) (string, error) {
	var id string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		categoryID, err := categoryIDBySlug(ctx, tx, in.Category)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO questions (category_id, prompt, prompt_norm, difficulty, status, source, region,
			                       panel_size, panel_coverage, quality_score, review_note,
			                       created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5::question_status, 'human', $6, 100, $7, $8, $9, $10, $10)
			RETURNING id`,
			categoryID, in.Prompt, editorial.Normalize(in.Prompt), in.Difficulty, in.Status, in.Region,
			editorial.Share(editorial.Points(in.Answers)), humanQuality, in.Note, userID).Scan(&id); err != nil {
			return err
		}
		for i, a := range in.Answers {
			// $4 is cast so that one parameter can feed a smallint column and an
			// integer one; without the casts Postgres refuses to guess a type.
			if _, err := tx.Exec(ctx, `
				INSERT INTO answers (question_id, rank, text, points, panel_count, share)
				VALUES ($1, $2, $3, $4::int, $4::int, $5)`,
				id, i+1, a.Text, a.Points, editorial.Share(a.Points)); err != nil {
				return err
			}
		}
		return nil
	})
	return id, translate(err)
}

type answerRow struct {
	id      string
	text    string
	points  int
	aliases []string
}

// UpdateQuestion saves an editor's changes.
//
// The save is refused with ErrStale if the question has been saved since the
// editor opened it, so two people cannot overwrite each other without noticing.
//
// A board that did not change is left exactly as it is. One that did is written
// back as the editor's own survey of 100: the panel evidence an AI-written
// question carried described the old board and would be a lie next to the new
// one. An answer whose words survive keeps its row (and so its history of
// being picked and any phrasings recorded against it), even if its place moved.
func (s *Store) UpdateQuestion(ctx context.Context, id string, in editorial.QuestionInput, userID string) error {
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var revision int
		if err := tx.QueryRow(ctx, `SELECT revision FROM questions WHERE id = $1 FOR UPDATE`, id).Scan(&revision); err != nil {
			return err
		}
		if revision != in.Revision {
			return ErrStale
		}
		categoryID, err := categoryIDBySlug(ctx, tx, in.Category)
		if err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `SELECT id, text, points, aliases FROM answers WHERE question_id = $1 ORDER BY rank`, id)
		if err != nil {
			return err
		}
		var existing []answerRow
		var current []editorial.AnswerInput
		for rows.Next() {
			var r answerRow
			if err := rows.Scan(&r.id, &r.text, &r.points, &r.aliases); err != nil {
				rows.Close()
				return err
			}
			existing = append(existing, r)
			current = append(current, editorial.AnswerInput{Text: r.text, Points: r.points})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		boardChanged := !editorial.SameBoard(current, in.Answers)

		if _, err := tx.Exec(ctx, `
			UPDATE questions
			   SET category_id = $2, prompt = $3, prompt_norm = $4, difficulty = $5,
			       status = $6::question_status, region = $7, review_note = $8,
			       updated_by = $9, edited_at = now(), revision = revision + 1,
			       panel_size     = CASE WHEN $10 THEN 100 ELSE panel_size END,
			       panel_coverage = CASE WHEN $10 THEN $11::numeric ELSE panel_coverage END
			 WHERE id = $1`,
			id, categoryID, in.Prompt, editorial.Normalize(in.Prompt), in.Difficulty, in.Status,
			in.Region, in.Note, userID, boardChanged, editorial.Share(editorial.Points(in.Answers))); err != nil {
			return err
		}
		if !boardChanged {
			return nil
		}
		return syncAnswers(ctx, tx, id, existing, in.Answers)
	})
	return translate(err)
}

// syncAnswers makes the stored board match the editor's, reusing the row of any
// answer whose words are unchanged.
func syncAnswers(ctx context.Context, tx pgx.Tx, questionID string, existing []answerRow, board []editorial.AnswerInput) error {
	byWords := map[string]int{}
	for i, r := range existing {
		key := editorial.Normalize(r.text)
		if _, taken := byWords[key]; !taken {
			byWords[key] = i
		}
	}

	// Rank is unique per question. Moving every row out of the way first lets rows
	// swap places without two of them briefly holding the same rank.
	if _, err := tx.Exec(ctx, `UPDATE answers SET rank = rank + 1000 WHERE question_id = $1`, questionID); err != nil {
		return err
	}
	used := map[int]bool{}
	for i, a := range board {
		rank := i + 1
		if at, ok := byWords[editorial.Normalize(a.Text)]; ok && !used[at] {
			used[at] = true
			if _, err := tx.Exec(ctx, `
				UPDATE answers
				   SET rank = $2, text = $3, points = $4::int, panel_count = $4::int, share = $5
				 WHERE id = $1`,
				existing[at].id, rank, a.Text, a.Points, editorial.Share(a.Points)); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO answers (question_id, rank, text, points, panel_count, share)
			VALUES ($1, $2, $3, $4::int, $4::int, $5)`,
			questionID, rank, a.Text, a.Points, editorial.Share(a.Points)); err != nil {
			return err
		}
	}
	// Whatever is still parked out of the way is an answer the editor removed.
	_, err := tx.Exec(ctx, `DELETE FROM answers WHERE question_id = $1 AND rank > 1000`, questionID)
	return err
}

// RegionCount is how many questions are written for a region, of any status.
type RegionCount struct {
	Region string `json:"region"`
	Count  int    `json:"count"`
}

// RegionsInUse lists every region some question is written for, whatever its
// status. It fills the region pickers: a region with only drafts is still one the
// editor is working on.
func (s *Store) RegionsInUse(ctx context.Context) ([]RegionCount, error) {
	rows, err := s.pool.Query(ctx, `SELECT region, count(*) FROM questions GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RegionCount{}
	for rows.Next() {
		var r RegionCount
		if err := rows.Scan(&r.Region, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return regionBefore(out[i].Region, out[i].Count, out[j].Region, out[j].Count) })
	return out, nil
}

// QuestionWith finds the question in a category that already uses this wording,
// so a clash can say which one it is rather than only that there is one.
func (s *Store) QuestionWith(ctx context.Context, categorySlug, prompt string) (id, status string, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT q.id, q.status::text
		  FROM questions q JOIN categories c ON c.id = q.category_id
		 WHERE c.slug = $1 AND q.prompt_norm = $2`, categorySlug, editorial.Normalize(prompt)).Scan(&id, &status)
	return id, status, translate(err)
}

// SimilarQuestion is an existing question worded much like one being written.
type SimilarQuestion struct {
	ID         string  `json:"id"`
	Prompt     string  `json:"prompt"`
	Category   string  `json:"category"`
	Region     string  `json:"region"`
	Status     string  `json:"status"`
	TimesAsked int     `json:"timesAsked"`
	Similarity float64 `json:"similarity"`
}

// SimilarityFloor is how alike two prompts must be before an editor is told.
//
// It was chosen from measurements, not taste. Rewordings of one question score
// 0.69 to 0.75 ("...leave the house" / "...go out of the house"), with looser ones
// down to 0.54. Different questions that share a stock opening score as high as
// 0.60 ("Name something people do the moment their team scores" / "...they wake
// up"). The two groups overlap, so no floor is perfect; this one has no false
// alarm anywhere in the starter bank and still catches the clear rewordings. A
// warning that cries wolf gets ignored, which is worse than missing a loose
// rewording the editor is likely to notice anyway. A test holds the floor above
// the most alike pair of different questions in the bank.
const SimilarityFloor = 0.65

// SimilarQuestions finds questions worded like this one, across every category
// and status: a question archived last year is still a repeat.
func (s *Store) SimilarQuestions(ctx context.Context, prompt, excludeID string, limit int) ([]SimilarQuestion, error) {
	norm := editorial.Normalize(prompt)
	out := []SimilarQuestion{}
	if norm == "" {
		return out, nil
	}
	var exclude *string
	if excludeID != "" {
		exclude = &excludeID
	}
	rows, err := s.pool.Query(ctx, `
		SELECT q.id, q.prompt, c.name, q.region, q.status::text, q.times_asked,
		       similarity(q.prompt_norm, $1)::float8 AS sim
		  FROM questions q JOIN categories c ON c.id = q.category_id
		 WHERE ($2::uuid IS NULL OR q.id <> $2::uuid)
		   AND q.prompt_norm % $1
		   AND similarity(q.prompt_norm, $1) >= $3
		 ORDER BY sim DESC, q.id
		 LIMIT $4`, norm, exclude, SimilarityFloor, limit)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var sq SimilarQuestion
		if err := rows.Scan(&sq.ID, &sq.Prompt, &sq.Category, &sq.Region, &sq.Status, &sq.TimesAsked, &sq.Similarity); err != nil {
			return out, err
		}
		out = append(out, sq)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------------ bulk

// BulkChange is what to do to a set of questions. Empty fields are left alone.
type BulkChange struct {
	Status     string
	Region     string
	Category   string // a category slug
	Difficulty string
}

type BulkSkip struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type BulkResult struct {
	Updated int        `json:"updated"`
	Skipped []BulkSkip `json:"skipped"`
}

// BulkUpdate applies one change to many questions. A question that cannot take
// it (a draft with too few answers cannot go live; a question cannot move to a
// category that already has its wording) is skipped with a reason and the rest
// go ahead, all in one transaction.
func (s *Store) BulkUpdate(ctx context.Context, ids []string, ch BulkChange, userID string) (BulkResult, error) {
	res := BulkResult{Skipped: []BulkSkip{}}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var targetCategory, targetName string
		if ch.Category != "" {
			if err := tx.QueryRow(ctx, `SELECT id, name FROM categories WHERE slug = $1`, ch.Category).
				Scan(&targetCategory, &targetName); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNoCategory
				}
				return err
			}
		}
		for _, id := range ids {
			var status, norm, categoryID string
			var answers int
			err := tx.QueryRow(ctx, `
				SELECT q.status::text, q.prompt_norm, q.category_id,
				       (SELECT count(*) FROM answers a WHERE a.question_id = q.id)
				  FROM questions q WHERE q.id = $1 FOR UPDATE`, id).Scan(&status, &norm, &categoryID, &answers)
			if errors.Is(err, pgx.ErrNoRows) {
				res.Skipped = append(res.Skipped, BulkSkip{ID: id, Reason: "No longer exists."})
				continue
			}
			if err != nil {
				return err
			}
			if ch.Status == "approved" && status != "approved" &&
				(answers < editorial.MinLiveAnswers || answers > editorial.MaxAnswers) {
				res.Skipped = append(res.Skipped, BulkSkip{ID: id, Reason: fmt.Sprintf(
					"Needs at least %d answers to go live; it has %d.", editorial.MinLiveAnswers, answers)})
				continue
			}
			if targetCategory != "" && targetCategory != categoryID {
				var clash bool
				if err := tx.QueryRow(ctx,
					`SELECT EXISTS (SELECT 1 FROM questions WHERE category_id = $1 AND prompt_norm = $2 AND id <> $3)`,
					targetCategory, norm, id).Scan(&clash); err != nil {
					return err
				}
				if clash {
					res.Skipped = append(res.Skipped, BulkSkip{ID: id, Reason: "Already has a twin in " + targetName + "."})
					continue
				}
			}
			if _, err := tx.Exec(ctx, `
				UPDATE questions
				   SET status     = COALESCE(NULLIF($2, '')::question_status, status),
				       region     = COALESCE(NULLIF($3, ''), region),
				       difficulty = COALESCE(NULLIF($4, ''), difficulty),
				       category_id = COALESCE(NULLIF($5, '')::uuid, category_id),
				       updated_by = $6, edited_at = now(), revision = revision + 1
				 WHERE id = $1`,
				id, ch.Status, ch.Region, ch.Difficulty, targetCategory, userID); err != nil {
				return err
			}
			res.Updated++
		}
		return nil
	})
	return res, translate(err)
}
