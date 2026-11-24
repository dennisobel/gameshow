package store

import (
	"context"
	"encoding/json"
	"time"
)

// What the game may ask a player, in the queries below that choose or count questions:
// approved ones written for everyone (region = 'global'), and, if the player chose a
// region, approved ones written for that region.
//
// A question written for one country must not be put to players in general: a matatu
// question asked in Lagos is just a bad question. So a regional question is asked only
// of a player who has chosen its region, and never otherwise. The region is a plain
// string here: "" (or "global") means the player chose none.
//
// RegionClause is the condition, with the region as its first argument. It is shared
// so that what is counted, what is drawn and what is offered cannot disagree.
const regionClause = `(q.region = 'global' OR ($1 <> '' AND q.region = $1))`

// playableRegion turns the editor-facing "global" into the "no region" the queries use.
func playableRegion(region string) string {
	if region == "global" {
		return ""
	}
	return region
}

// Categories lists what players can pick, with how many questions each has for a player
// who chose this region ("" for none).
func (s *Store) Categories(ctx context.Context, region string) ([]Category, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, c.slug, c.name, c.tagline, c.icon, c.accent, c.locale, c.sort_order,
		       count(q.id) FILTER (WHERE q.status = 'approved' AND `+regionClause+`) AS question_count
		  FROM categories c
		  LEFT JOIN questions q ON q.category_id = c.id
		 WHERE c.is_active
		 GROUP BY c.id
		 ORDER BY c.sort_order, c.name`, playableRegion(region))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Tagline, &c.Icon, &c.Accent,
			&c.Locale, &c.SortOrder, &c.QuestionCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CategoryBySlug(ctx context.Context, slug string) (Category, error) {
	var c Category
	err := s.pool.QueryRow(ctx, `
		SELECT c.id, c.slug, c.name, c.tagline, c.icon, c.accent, c.locale, c.sort_order,
		       (SELECT count(*) FROM questions q WHERE q.category_id = c.id AND q.status = 'approved' AND q.region = 'global')
		  FROM categories c WHERE c.slug = $1 AND c.is_active`, slug).
		Scan(&c.ID, &c.Slug, &c.Name, &c.Tagline, &c.Icon, &c.Accent, &c.Locale, &c.SortOrder, &c.QuestionCount)
	return c, translate(err)
}

// PoolQuestion is a question a game could ask.
type PoolQuestion struct {
	ID         string
	Difficulty string
	// Local is true if it was written for the player's region rather than for everyone.
	Local bool
}

// PlayableQuestions lists what a game in this category may ask a player who chose this
// region ("" for none), in a stable order so that a given spin seed always resolves to
// the same questions.
func (s *Store) PlayableQuestions(ctx context.Context, categoryID, region string) ([]PoolQuestion, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT q.id, q.difficulty, q.region <> 'global'
		  FROM questions q
		 WHERE q.category_id = $2 AND q.status = 'approved' AND `+regionClause+`
		 ORDER BY q.id`, playableRegion(region), categoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PoolQuestion
	for rows.Next() {
		var q PoolQuestion
		if err := rows.Scan(&q.ID, &q.Difficulty, &q.Local); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// LastPlayed says when this user last played each of these questions: a round of a
// match they were in, against a person or the computer. A question they have never
// played is absent from the answer. The game steers away from what is in it.
func (s *Store) LastPlayed(ctx context.Context, userID string, ids []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	if userID == "" || len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT mr.question_id::text, max(mr.created_at)
		  FROM match_rounds mr
		  JOIN matches m ON m.id = mr.match_id
		 WHERE mr.question_id = ANY($2::uuid[])
		   AND (m.p1_user_id = $1::uuid OR (m.p2_user_id = $1::uuid AND NOT m.p2_is_bot))
		 GROUP BY 1`, userID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

// OfferedRegion is a region with enough live questions to be worth offering players.
type OfferedRegion struct {
	Code      string `json:"code"`
	Questions int    `json:"questions"`
}

// MinOfferedQuestions is how many live questions a region needs before the game offers
// it: a full game's worth. A region with two questions would be a choice that changes
// almost nothing, so it waits until the editor has written enough for it to matter.
const MinOfferedQuestions = 5

// OfferedRegions lists the regions the game offers players: those with at least
// MinOfferedQuestions live questions in categories that are shown, most first.
func (s *Store) OfferedRegions(ctx context.Context) ([]OfferedRegion, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT q.region, count(*)
		  FROM questions q JOIN categories c ON c.id = q.category_id
		 WHERE q.status = 'approved' AND q.region <> 'global' AND c.is_active
		 GROUP BY q.region
		HAVING count(*) >= $1
		 ORDER BY count(*) DESC, q.region`, MinOfferedQuestions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OfferedRegion{}
	for rows.Next() {
		var r OfferedRegion
		if err := rows.Scan(&r.Code, &r.Questions); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RandomApprovedQuestionIDs picks up to n playable questions at random, none of them in
// `exclude`, for a player who chose this region ("" for none). It tops up the
// tie-breakers when a category is too small to supply them itself.
func (s *Store) RandomApprovedQuestionIDs(ctx context.Context, exclude []string, n int, region string) ([]string, error) {
	// A nil slice reaches Postgres as NULL, and NOT (x = ANY(NULL)) is NULL, which would
	// exclude every question rather than none.
	if exclude == nil {
		exclude = []string{}
	}
	rows, err := s.pool.Query(ctx, `
		SELECT q.id FROM questions q
		 WHERE q.status = 'approved' AND `+regionClause+` AND NOT (q.id = ANY($2::uuid[]))
		 ORDER BY random() LIMIT $3`, playableRegion(region), exclude, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// QuestionsWithAnswers loads full questions, answers included, preserving the
// order of the ids given.
func (s *Store) QuestionsWithAnswers(ctx context.Context, ids []string) ([]Question, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT q.id, q.category_id, c.slug, q.prompt, q.difficulty, q.status::text, q.source::text,
		       q.panel_size, q.panel_coverage, q.quality_score,
		       COALESCE(
		           (SELECT json_agg(json_build_object(
		                       'id', a.id, 'rank', a.rank, 'text', a.text,
		                       'points', a.points, 'panelCount', a.panel_count,
		                       'aliases', a.aliases) ORDER BY a.rank)
		              FROM answers a WHERE a.question_id = q.id),
		           '[]'::json)
		  FROM questions q
		  JOIN categories c ON c.id = q.category_id
		 WHERE q.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := map[string]Question{}
	for rows.Next() {
		var q Question
		var raw []byte
		if err := rows.Scan(&q.ID, &q.CategoryID, &q.CategorySlug, &q.Prompt, &q.Difficulty,
			&q.Status, &q.Source, &q.PanelSize, &q.PanelCoverage, &q.QualityScore, &raw); err != nil {
			return nil, err
		}
		var answers []struct {
			ID         string   `json:"id"`
			Rank       int      `json:"rank"`
			Text       string   `json:"text"`
			Points     int      `json:"points"`
			PanelCount int      `json:"panelCount"`
			Aliases    []string `json:"aliases"`
		}
		if err := json.Unmarshal(raw, &answers); err != nil {
			return nil, err
		}
		for _, a := range answers {
			q.Answers = append(q.Answers, Answer{
				ID: a.ID, Rank: a.Rank, Text: a.Text,
				Points: a.Points, PanelCount: a.PanelCount, Aliases: a.Aliases,
			})
		}
		byID[q.ID] = q
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]Question, 0, len(ids))
	for _, id := range ids {
		if q, ok := byID[id]; ok {
			out = append(out, q)
		}
	}
	return out, nil
}

func (s *Store) RecordQuestionServed(ctx context.Context, ids []string) {
	if len(ids) == 0 {
		return
	}
	_, _ = s.pool.Exec(ctx,
		`UPDATE questions SET times_served = times_served + 1 WHERE id = ANY($1)`, ids)
}

func (s *Store) RecordQuestionSolved(ctx context.Context, id string) {
	_, _ = s.pool.Exec(ctx, `UPDATE questions SET times_solved = times_solved + 1 WHERE id = $1`, id)
}

// ------------------------------------------------------------- review queue

func (s *Store) ReviewQueue(ctx context.Context, limit int) ([]ReviewItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT q.id, c.slug, q.prompt, q.difficulty, q.status::text, q.source::text,
		       q.panel_size, q.panel_coverage, q.quality_score, q.judge_scores,
		       q.review_note, q.generation_id, q.created_at,
		       COALESCE(
		           (SELECT json_agg(json_build_object(
		                       'id', a.id, 'rank', a.rank, 'text', a.text,
		                       'points', a.points, 'panelCount', a.panel_count,
		                       'aliases', a.aliases) ORDER BY a.rank)
		              FROM answers a WHERE a.question_id = q.id),
		           '[]'::json)
		  FROM questions q
		  JOIN categories c ON c.id = q.category_id
		 WHERE q.status = 'review'
		 ORDER BY q.quality_score DESC, q.created_at
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ReviewItem{}
	for rows.Next() {
		var it ReviewItem
		var judge, answers []byte
		if err := rows.Scan(&it.ID, &it.CategorySlug, &it.Prompt, &it.Difficulty, &it.Status,
			&it.Source, &it.PanelSize, &it.PanelCoverage, &it.QualityScore, &judge,
			&it.ReviewNote, &it.GenerationID, &it.CreatedAt, &answers); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(judge, &it.JudgeScores)
		_ = json.Unmarshal(answers, &it.Board)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) SetQuestionStatus(ctx context.Context, id, status, note string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE questions SET status = $2::question_status, review_note = $3 WHERE id = $1`,
		id, status, note)
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// EnqueueGeneration adds a job for the Python worker to pick up.
func (s *Store) EnqueueGeneration(ctx context.Context, categoryID string, requestedBy *string, request any) (string, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	var id string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO generations (category_id, requested_by, request)
		VALUES ($1, $2, $3) RETURNING id`, categoryID, requestedBy, body).Scan(&id)
	return id, translate(err)
}

type GenerationStatus struct {
	ID         string         `json:"id"`
	Status     string         `json:"status"`
	Category   string         `json:"category"`
	Request    map[string]any `json:"request"`
	Result     map[string]any `json:"result"`
	CostUSD    float64        `json:"costUsd"`
	LatencyMS  int            `json:"latencyMs"`
	Error      string         `json:"error,omitempty"`
	CreatedAt  string         `json:"createdAt"`
	FinishedAt *string        `json:"finishedAt,omitempty"`
}

func (s *Store) Generations(ctx context.Context, limit int) ([]GenerationStatus, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.status, COALESCE(c.slug, ''), g.request, g.result,
		       g.cost_usd, g.latency_ms, g.error,
		       to_char(g.created_at, 'YYYY-MM-DD"T"HH24:MI:SSZ'),
		       to_char(g.finished_at, 'YYYY-MM-DD"T"HH24:MI:SSZ')
		  FROM generations g
		  LEFT JOIN categories c ON c.id = g.category_id
		 ORDER BY g.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []GenerationStatus{}
	for rows.Next() {
		var g GenerationStatus
		var req, res []byte
		if err := rows.Scan(&g.ID, &g.Status, &g.Category, &req, &res,
			&g.CostUSD, &g.LatencyMS, &g.Error, &g.CreatedAt, &g.FinishedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(req, &g.Request)
		_ = json.Unmarshal(res, &g.Result)
		out = append(out, g)
	}
	return out, rows.Err()
}
