package seed_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
	"github.com/dennisobel/gameshow/apps/api/internal/seed"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
	"github.com/dennisobel/gameshow/apps/api/internal/testdb"
)

// These need a real Postgres (see package testdb) and skip without one.

var (
	bg  = context.Background()
	log = slog.New(slog.DiscardHandler)
)

func count(t *testing.T, st *store.Store, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := st.Pool().QueryRow(bg, sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestLoadAddsTheStarterBankOnce(t *testing.T) {
	st := testdb.New(t)

	first, err := seed.Load(bg, st.Pool(), log)
	if err != nil {
		t.Fatal(err)
	}
	if first.Categories == 0 || first.QuestionsAdded == 0 {
		t.Fatalf("first load added nothing: %+v", first)
	}
	if n := count(t, st, `SELECT count(*) FROM questions WHERE source = 'seed' AND status = 'approved'`); n != first.QuestionsAdded {
		t.Errorf("%d starter questions stored, report says %d", n, first.QuestionsAdded)
	}
	if n := count(t, st, `SELECT count(*) FROM questions WHERE source = 'seed' AND seed_key IS NULL`); n != 0 {
		t.Errorf("%d starter questions have no seed_key", n)
	}

	second, err := seed.Load(bg, st.Pool(), log)
	if err != nil {
		t.Fatal(err)
	}
	if second.QuestionsAdded != 0 {
		t.Errorf("a second load added %d questions", second.QuestionsAdded)
	}
}

// The starter bank is loaded on every boot. Once the back office exists it also has
// owners, and what they do to it has to survive a restart: a renamed category must
// not be renamed back, an archived question must not be revived, and a question
// whose typo was fixed must not come back beside the fix.
func TestLoadNeverUndoesWhatEditorsHaveDone(t *testing.T) {
	st := testdb.New(t)
	if _, err := seed.Load(bg, st.Pool(), log); err != nil {
		t.Fatal(err)
	}
	total := count(t, st, `SELECT count(*) FROM questions`)

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := st.Pool().Exec(bg, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	// A category renamed, recoloured, hidden and moved to the back.
	exec(`UPDATE categories SET name = 'Daily Life', accent = '#123456', is_active = false, sort_order = 999
	       WHERE slug = 'everyday'`)

	// A question reworded (as an editor fixing a typo would).
	var original string
	if err := st.Pool().QueryRow(bg, `
		SELECT q.id::text FROM questions q JOIN categories c ON c.id = q.category_id
		 WHERE c.slug = 'food' ORDER BY q.id LIMIT 1`).Scan(&original); err != nil {
		t.Fatal(err)
	}
	var oldNorm string
	if err := st.Pool().QueryRow(bg, `SELECT prompt_norm FROM questions WHERE id = $1`, original).Scan(&oldNorm); err != nil {
		t.Fatal(err)
	}
	reworded := "Name something people say about the food at weddings."
	exec(`UPDATE questions SET prompt = $2, prompt_norm = $3 WHERE id = $1`, original, reworded, editorial.Normalize(reworded))

	// A question archived.
	var archived string
	if err := st.Pool().QueryRow(bg, `
		SELECT q.id::text FROM questions q JOIN categories c ON c.id = q.category_id
		 WHERE c.slug = 'music' ORDER BY q.id LIMIT 1`).Scan(&archived); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE questions SET status = 'retired' WHERE id = $1`, archived)

	// A question moved to another category.
	var moved string
	if err := st.Pool().QueryRow(bg, `
		SELECT q.id::text FROM questions q JOIN categories c ON c.id = q.category_id
		 WHERE c.slug = 'tech' ORDER BY q.id LIMIT 1`).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE questions SET category_id = (SELECT id FROM categories WHERE slug = 'kenya') WHERE id = $1`, moved)

	// Several restarts.
	for range 3 {
		rep, err := seed.Load(bg, st.Pool(), log)
		if err != nil {
			t.Fatal(err)
		}
		if rep.QuestionsAdded != 0 {
			t.Fatalf("a restart added %d questions", rep.QuestionsAdded)
		}
	}

	if n := count(t, st, `SELECT count(*) FROM questions`); n != total {
		t.Errorf("the bank has %d questions, was %d", n, total)
	}
	if n := count(t, st, `SELECT count(*) FROM questions WHERE prompt_norm = $1`, oldNorm); n != 0 {
		t.Error("the original wording came back beside the corrected one")
	}
	if n := count(t, st, `SELECT count(*) FROM questions WHERE prompt = $1`, reworded); n != 1 {
		t.Errorf("the corrected question exists %d times", n)
	}
	if n := count(t, st, `SELECT count(*) FROM questions WHERE id = $1 AND status = 'retired'`, archived); n != 1 {
		t.Error("an archived question was revived")
	}
	if n := count(t, st, `SELECT count(*) FROM questions q JOIN categories c ON c.id = q.category_id
	                       WHERE q.id = $1 AND c.slug = 'kenya'`, moved); n != 1 {
		t.Error("a moved question went back")
	}
	if n := count(t, st, `SELECT count(*) FROM categories
	                       WHERE slug = 'everyday' AND name = 'Daily Life' AND accent = '#123456'
	                         AND NOT is_active AND sort_order = 999`); n != 1 {
		t.Error("a category's edits were overwritten by the starter file")
	}
}

// If a person wrote a question before the starter bank ever loaded, the starter
// copy is the one that gives way.
func TestLoadYieldsToAQuestionAnEditorAlreadyWrote(t *testing.T) {
	st := testdb.New(t)
	if _, err := st.Pool().Exec(bg, `INSERT INTO categories (slug, name) VALUES ('everyday', 'Everyday')`); err != nil {
		t.Fatal(err)
	}
	prompt := "Name something people forget when they leave the house."
	if _, err := st.Pool().Exec(bg, `
		INSERT INTO questions (category_id, prompt, prompt_norm, status, source)
		VALUES ((SELECT id FROM categories WHERE slug = 'everyday'), $1, $2, 'draft', 'human')`,
		prompt, editorial.Normalize(prompt)); err != nil {
		t.Fatalf("setup: %v", err)
	}

	if _, err := seed.Load(bg, st.Pool(), log); err != nil {
		t.Fatalf("the starter bank must not fail over a clash: %v", err)
	}
	if n := count(t, st, `SELECT count(*) FROM questions WHERE prompt_norm = $1`, editorial.Normalize(prompt)); n != 1 {
		t.Errorf("%d questions share the wording", n)
	}
	if n := count(t, st, `SELECT count(*) FROM questions WHERE prompt_norm = $1 AND source = 'human' AND status = 'draft'`,
		editorial.Normalize(prompt)); n != 1 {
		t.Error("the editor's question was replaced")
	}
}
