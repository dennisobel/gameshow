package store

import (
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"

	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
)

// AdminCategory is a category as the back office manages it: hidden ones
// included, with a count of what is in it by status.
type AdminCategory struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Tagline   string `json:"tagline"`
	Accent    string `json:"accent"`
	SortOrder int    `json:"sortOrder"`
	Active    bool   `json:"active"`
	Live      int    `json:"live"`
	// Playable is the part of Live a game can actually ask today: written for
	// everyone. A category needs five of these to start a game, whatever else is in it.
	Playable int `json:"playable"`
	Drafts   int `json:"drafts"`
	Review   int `json:"review"`
	Retired  int `json:"retired"`
}

const adminCategoryCols = `
	c.slug::text, c.name, c.tagline, c.accent, c.sort_order, c.is_active,
	count(q.id) FILTER (WHERE q.status = 'approved'),
	count(q.id) FILTER (WHERE q.status = 'approved' AND q.region = 'global'),
	count(q.id) FILTER (WHERE q.status = 'draft'),
	count(q.id) FILTER (WHERE q.status = 'review'),
	count(q.id) FILTER (WHERE q.status = 'retired')`

func scanAdminCategory(row interface{ Scan(...any) error }) (AdminCategory, error) {
	var c AdminCategory
	err := row.Scan(&c.Slug, &c.Name, &c.Tagline, &c.Accent, &c.SortOrder, &c.Active,
		&c.Live, &c.Playable, &c.Drafts, &c.Review, &c.Retired)
	return c, translate(err)
}

// AdminCategories lists every category, the hidden ones too, in play order.
func (s *Store) AdminCategories(ctx context.Context) ([]AdminCategory, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+adminCategoryCols+`
		  FROM categories c LEFT JOIN questions q ON q.category_id = c.id
		 GROUP BY c.id
		 ORDER BY c.sort_order, c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminCategory{}
	for rows.Next() {
		c, err := scanAdminCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AdminCategory loads one category by slug.
func (s *Store) AdminCategory(ctx context.Context, slug string) (AdminCategory, error) {
	return scanAdminCategory(s.pool.QueryRow(ctx, `
		SELECT `+adminCategoryCols+`
		  FROM categories c LEFT JOIN questions q ON q.category_id = c.id
		 WHERE c.slug = $1
		 GROUP BY c.id`, slug))
}

// CreateCategory adds a category at the end of the list. Its slug comes from its
// name; if that is taken, a number is added ("music", "music-2").
func (s *Store) CreateCategory(ctx context.Context, name, tagline, accent string) (AdminCategory, error) {
	base := editorial.Slugify(name)
	if base == "" {
		base = "category"
	}
	var slug string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var next int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(sort_order), 0) + 10 FROM categories`).Scan(&next); err != nil {
			return err
		}
		for n := 1; n <= 50; n++ {
			candidate := base
			if n > 1 {
				candidate = fmt.Sprintf("%s-%d", base, n)
			}
			err := tx.QueryRow(ctx, `
				INSERT INTO categories (slug, name, tagline, accent, sort_order)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (slug) DO NOTHING
				RETURNING slug::text`, candidate, name, tagline, accent, next).Scan(&slug)
			if err == nil {
				return nil
			}
			if err != pgx.ErrNoRows {
				return err
			}
		}
		return ErrConflict
	})
	if err != nil {
		return AdminCategory{}, translate(err)
	}
	return s.AdminCategory(ctx, slug)
}

// CategoryUpdate is a change to a category. A nil field is left alone.
type CategoryUpdate struct {
	Name    *string
	Tagline *string
	Accent  *string
	Active  *bool
}

// UpdateCategory edits a category. Its slug never changes: share links and the
// game's own memory of a category refer to it.
func (s *Store) UpdateCategory(ctx context.Context, slug string, u CategoryUpdate) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE categories
		   SET name      = COALESCE($2, name),
		       tagline   = COALESCE($3, tagline),
		       accent    = COALESCE($4, accent),
		       is_active = COALESCE($5, is_active)
		 WHERE slug = $1`, slug, u.Name, u.Tagline, u.Accent, u.Active)
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReorderCategories sets the order players see categories in. The list must name
// every category exactly once, so an order can never silently drop one.
func (s *Store) ReorderCategories(ctx context.Context, slugs []string) error {
	return translate(s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT slug::text FROM categories`)
		if err != nil {
			return err
		}
		var have []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				rows.Close()
				return err
			}
			have = append(have, s)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		want := append([]string(nil), slugs...)
		sort.Strings(have)
		sort.Strings(want)
		if len(have) != len(want) {
			return ErrNotFound
		}
		for i := range have {
			if have[i] != want[i] {
				return ErrNotFound
			}
		}
		for i, slug := range slugs {
			if _, err := tx.Exec(ctx, `UPDATE categories SET sort_order = $2 WHERE slug = $1`, slug, (i+1)*10); err != nil {
				return err
			}
		}
		return nil
	}))
}
