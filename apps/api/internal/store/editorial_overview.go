package store

import (
	"context"
	"sort"
	"time"
)

// What the Overview page is built from. It answers the questions a person who
// adds questions every fortnight actually has: how much have I got, how much of
// it has never been used, which categories and regions are thin, and are
// players being asked things they have already played?

// WindowDays is the look-back for "recent" figures. The editor writes in
// fortnightly batches, so a fortnight is the unit that matters.
const WindowDays = 14

type OverviewTotals struct {
	Live    int `json:"live"`
	Fresh   int `json:"fresh"` // live and never asked
	Drafts  int `json:"drafts"`
	Review  int `json:"review"` // written by the AI, waiting for a person
	Retired int `json:"retired"`
	// Added is how many questions were written in the window, by a person or the
	// AI. The starter bank does not count: it is not anyone's fortnight's work.
	Added int `json:"added"`
	// Asked is how many rounds were played in the window.
	Asked int `json:"asked"`
}

type CategoryStock struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Accent string `json:"accent"`
	Active bool   `json:"active"`
	Live   int    `json:"live"`
	Fresh  int    `json:"fresh"`
	Drafts int    `json:"drafts"`
	Review int    `json:"review"`
	// AskedTotal is every ask of this category's live questions, ever. Asked is
	// the part of it in the window.
	AskedTotal int `json:"askedTotal"`
	Asked      int `json:"asked"`
	// Regions is the live questions by region, "global" included.
	Regions map[string]int `json:"regions"`
}

type RegionStock struct {
	Region string `json:"region"`
	Live   int    `json:"live"`
	// Offered is whether the game offers players this region as a choice: it has enough
	// live questions, in categories that are shown. It is read from the same query the
	// game uses, so what the back office says and what a player sees cannot disagree.
	// Global is never a choice, so it is never offered.
	Offered bool `json:"offered"`
}

type DayCount struct {
	Day   string `json:"day"` // YYYY-MM-DD, UTC
	Asked int    `json:"asked"`
}

type QuestionLine struct {
	ID          string     `json:"id"`
	Prompt      string     `json:"prompt"`
	Category    string     `json:"category"`
	Region      string     `json:"region"`
	Status      string     `json:"status"`
	TimesAsked  int        `json:"timesAsked"`
	LastAskedAt *time.Time `json:"lastAskedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// Repeats says how many of the questions put to players in the window were ones
// that player had played before. It is the direct measure of the thing more
// questions are meant to fix.
//
// The unit is a question put to a player, not a round. A live round puts its
// question to two people, so it counts twice: what is being measured is each
// player's experience of being asked something familiar, and a round between two
// strangers is two such experiences. (Rounds against the computer, and a person
// playing themselves in two tabs, count once.) That is why Asked is larger than
// the number of rounds played, and why the two must not be shown as if they were
// the same thing.
type Repeats struct {
	// Asked is how many times a question was put to a player in the window.
	Asked int `json:"asked"`
	// Repeats is how many of those the player had already been asked before.
	Repeats int `json:"repeats"`
}

type Overview struct {
	WindowDays int `json:"windowDays"`
	// OfferedMin is how many live questions a region needs before the game offers it.
	OfferedMin int             `json:"offeredMin"`
	Totals     OverviewTotals  `json:"totals"`
	Categories []CategoryStock `json:"categories"`
	Regions    []RegionStock   `json:"regions"`
	Activity   []DayCount      `json:"activity"`
	MostAsked  []QuestionLine  `json:"mostAsked"`
	Recent     []QuestionLine  `json:"recent"`
	Repeats    Repeats         `json:"repeats"`
}

// Overview gathers the figures. Several small queries rather than one large one:
// each is easy to read and to check, and the bank is a few thousand rows.
func (s *Store) Overview(ctx context.Context) (Overview, error) {
	o := Overview{
		WindowDays: WindowDays,
		OfferedMin: MinOfferedQuestions,
		Categories: []CategoryStock{},
		Regions:    []RegionStock{},
		Activity:   []DayCount{},
		MostAsked:  []QuestionLine{},
		Recent:     []QuestionLine{},
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'approved'),
		       count(*) FILTER (WHERE status = 'approved' AND times_asked = 0),
		       count(*) FILTER (WHERE status = 'draft'),
		       count(*) FILTER (WHERE status = 'review'),
		       count(*) FILTER (WHERE status = 'retired'),
		       count(*) FILTER (WHERE status <> 'retired' AND source <> 'seed'
		                          AND created_at >= now() - make_interval(days => $1))
		  FROM questions`, WindowDays).
		Scan(&o.Totals.Live, &o.Totals.Fresh, &o.Totals.Drafts, &o.Totals.Review,
			&o.Totals.Retired, &o.Totals.Added); err != nil {
		return o, err
	}
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM match_rounds WHERE created_at >= now() - make_interval(days => $1)`, WindowDays).
		Scan(&o.Totals.Asked); err != nil {
		return o, err
	}

	// Categories, with what is in each.
	byCat := map[string]*CategoryStock{}
	rows, err := s.pool.Query(ctx, `
		SELECT c.slug::text, c.name, c.accent, c.is_active,
		       count(q.id) FILTER (WHERE q.status = 'approved'),
		       count(q.id) FILTER (WHERE q.status = 'approved' AND q.times_asked = 0),
		       count(q.id) FILTER (WHERE q.status = 'draft'),
		       count(q.id) FILTER (WHERE q.status = 'review'),
		       COALESCE(sum(q.times_asked) FILTER (WHERE q.status = 'approved'), 0)
		  FROM categories c LEFT JOIN questions q ON q.category_id = c.id
		 GROUP BY c.id
		 ORDER BY c.sort_order, c.name`)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var c CategoryStock
		if err := rows.Scan(&c.Slug, &c.Name, &c.Accent, &c.Active,
			&c.Live, &c.Fresh, &c.Drafts, &c.Review, &c.AskedTotal); err != nil {
			rows.Close()
			return o, err
		}
		c.Regions = map[string]int{}
		o.Categories = append(o.Categories, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}
	for i := range o.Categories {
		byCat[o.Categories[i].Slug] = &o.Categories[i]
	}

	rows, err = s.pool.Query(ctx, `
		SELECT c.slug::text, q.region, count(*)
		  FROM questions q JOIN categories c ON c.id = q.category_id
		 WHERE q.status = 'approved'
		 GROUP BY 1, 2`)
	if err != nil {
		return o, err
	}
	regionTotals := map[string]int{}
	for rows.Next() {
		var slug, region string
		var n int
		if err := rows.Scan(&slug, &region, &n); err != nil {
			rows.Close()
			return o, err
		}
		if c := byCat[slug]; c != nil {
			c.Regions[region] = n
		}
		regionTotals[region] += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}
	offered, err := s.OfferedRegions(ctx)
	if err != nil {
		return o, err
	}
	isOffered := map[string]bool{}
	for _, r := range offered {
		isOffered[r.Code] = true
	}
	// Global first, then the rest by size.
	for region, n := range regionTotals {
		o.Regions = append(o.Regions, RegionStock{Region: region, Live: n, Offered: isOffered[region]})
	}
	sortRegions(o.Regions)

	rows, err = s.pool.Query(ctx, `
		SELECT c.slug::text, count(*)
		  FROM match_rounds mr
		  JOIN questions q   ON q.id = mr.question_id
		  JOIN categories c  ON c.id = q.category_id
		 WHERE mr.created_at >= now() - make_interval(days => $1)
		 GROUP BY 1`, WindowDays)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var slug string
		var n int
		if err := rows.Scan(&slug, &n); err != nil {
			rows.Close()
			return o, err
		}
		if c := byCat[slug]; c != nil {
			c.Asked = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}

	// Rounds played each day, for the last four weeks, with the quiet days shown
	// as zero rather than missing.
	rows, err = s.pool.Query(ctx, `
		SELECT to_char(days.d, 'YYYY-MM-DD'), COALESCE(r.n, 0)
		  FROM (SELECT (now() AT TIME ZONE 'UTC')::date - i AS d FROM generate_series(0, 27) AS i) days
		  LEFT JOIN (SELECT (created_at AT TIME ZONE 'UTC')::date AS day, count(*) AS n
		               FROM match_rounds
		              WHERE created_at >= now() - interval '30 days'
		              GROUP BY 1) r ON r.day = days.d
		 ORDER BY days.d`)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Day, &d.Asked); err != nil {
			rows.Close()
			return o, err
		}
		o.Activity = append(o.Activity, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}

	if o.MostAsked, err = s.questionLines(ctx, `
		WHERE q.status = 'approved' AND q.times_asked > 0
		ORDER BY q.times_asked DESC, q.last_asked_at DESC, q.id LIMIT 8`); err != nil {
		return o, err
	}
	if o.Recent, err = s.questionLines(ctx, `
		WHERE q.status <> 'retired' AND q.source <> 'seed'
		ORDER BY q.created_at DESC, q.id LIMIT 6`); err != nil {
		return o, err
	}

	// A repeat is a player being asked a question they have played before, in any
	// earlier match. The computer is not a player, and two tabs of one browser
	// playing each other are one player, so neither is counted twice.
	if err := s.pool.QueryRow(ctx, `
		WITH seats AS (
		    SELECT m.p1_user_id AS user_id, mr.question_id, mr.created_at
		      FROM match_rounds mr JOIN matches m ON m.id = mr.match_id
		     WHERE m.p1_user_id IS NOT NULL
		    UNION ALL
		    SELECT m.p2_user_id, mr.question_id, mr.created_at
		      FROM match_rounds mr JOIN matches m ON m.id = mr.match_id
		     WHERE m.p2_user_id IS NOT NULL AND NOT m.p2_is_bot
		       AND m.p1_user_id IS DISTINCT FROM m.p2_user_id
		), numbered AS (
		    SELECT created_at,
		           row_number() OVER (PARTITION BY user_id, question_id ORDER BY created_at) AS nth
		      FROM seats
		)
		SELECT count(*) FILTER (WHERE created_at >= now() - make_interval(days => $1)),
		       count(*) FILTER (WHERE created_at >= now() - make_interval(days => $1) AND nth > 1)
		  FROM numbered`, WindowDays).Scan(&o.Repeats.Asked, &o.Repeats.Repeats); err != nil {
		return o, err
	}
	return o, nil
}

func (s *Store) questionLines(ctx context.Context, tail string) ([]QuestionLine, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT q.id, q.prompt, c.name, q.region, q.status::text, q.times_asked, q.last_asked_at, q.created_at
		  FROM questions q JOIN categories c ON c.id = q.category_id `+tail)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QuestionLine{}
	for rows.Next() {
		var l QuestionLine
		if err := rows.Scan(&l.ID, &l.Prompt, &l.Category, &l.Region, &l.Status,
			&l.TimesAsked, &l.LastAskedAt, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// regionBefore orders regions for display: Global first, then the one with the
// most questions, then alphabetically, so the order is stable between loads.
func regionBefore(aRegion string, aN int, bRegion string, bN int) bool {
	if (aRegion == "global") != (bRegion == "global") {
		return aRegion == "global"
	}
	if aN != bN {
		return aN > bN
	}
	return aRegion < bRegion
}

func sortRegions(rs []RegionStock) {
	sort.Slice(rs, func(i, j int) bool { return regionBefore(rs[i].Region, rs[i].Live, rs[j].Region, rs[j].Live) })
}
