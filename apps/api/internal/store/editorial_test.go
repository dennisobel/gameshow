package store_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
	"github.com/dennisobel/gameshow/apps/api/internal/seed"
	"github.com/dennisobel/gameshow/apps/api/internal/spin"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
	"github.com/dennisobel/gameshow/apps/api/internal/testdb"
)

// These tests need a real Postgres (see package testdb) and skip without one.

var bg = context.Background()

type env struct {
	st   *store.Store
	user string // an editor's user id
	food string // the slug of a category
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testdb.New(t)
	u, err := st.CreateGuest(bg, "Dee Editor", 0)
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateCategory(bg, "Food & Drink", "", "#ff9f43")
	if err != nil {
		t.Fatal(err)
	}
	return &env{st: st, user: u.ID, food: c.Slug}
}

// board is n answers worth 22, 19, 16 ... points, named "Alpha", "Bravo" ... Any
// n up to eight adds up to under 100, as a real board must.
func board(n int) []editorial.AnswerInput {
	names := []string{"Alpha", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot", "Golf", "Hotel"}
	out := make([]editorial.AnswerInput, n)
	for i := range out {
		out[i] = editorial.AnswerInput{Text: names[i], Points: 22 - 3*i}
	}
	return out
}

// write validates and stores a question, failing the test if it is not valid.
func (e *env) write(t *testing.T, prompt string, mod ...func(*editorial.QuestionInput)) string {
	t.Helper()
	in := editorial.QuestionInput{
		Category: e.food, Prompt: prompt, Difficulty: "easy", Status: "approved", Answers: board(5),
	}
	for _, m := range mod {
		m(&in)
	}
	if problems := in.Validate(); len(problems) > 0 {
		t.Fatalf("test question %q is not valid: %v", prompt, problems)
	}
	id, err := e.st.CreateQuestion(bg, in, e.user)
	if err != nil {
		t.Fatalf("create %q: %v", prompt, err)
	}
	return id
}

func ans(text string, points int) editorial.AnswerInput {
	return editorial.AnswerInput{Text: text, Points: points}
}

func inCategory(slug string) func(*editorial.QuestionInput) {
	return func(q *editorial.QuestionInput) { q.Category = slug }
}
func inRegion(r string) func(*editorial.QuestionInput) {
	return func(q *editorial.QuestionInput) { q.Region = r }
}
func withStatus(s string) func(*editorial.QuestionInput) {
	return func(q *editorial.QuestionInput) { q.Status = s }
}
func withAnswers(a []editorial.AnswerInput) func(*editorial.QuestionInput) {
	return func(q *editorial.QuestionInput) { q.Answers = a }
}

// play records one round of a match with this question, as the live server does.
func (e *env) play(t *testing.T, questionID, categorySlug string, p1 string, p2 *string, winner *int) {
	t.Helper()
	cat, err := e.st.CategoryBySlug(bg, categorySlug)
	if err != nil {
		t.Fatal(err)
	}
	game, err := e.st.CreateGame(bg, store.NewGame{
		ShareCode: spin.NewShareCode(6), CategoryID: cat.ID, Rounds: 1, Seed: 1,
		QuestionIDs: []string{questionID}, Config: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	mode := "live"
	if p2 == nil {
		mode = "bot"
	}
	m, err := e.st.CreateMatch(bg, store.NewMatch{
		GameID: game.ID, HostID: &p1, P1User: &p1, P2User: p2,
		P1Name: "P1", P2Name: "P2", P2IsBot: p2 == nil, Mode: mode,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.CloseRound(bg, store.RoundResult{
		MatchID: m.ID, RoundNo: 1, QuestionID: questionID, Winner: winner, Points: 10,
	}); err != nil {
		t.Fatal(err)
	}
}

func (e *env) detail(t *testing.T, id string) store.EditorQuestion {
	t.Helper()
	q, err := e.st.EditorQuestionByID(bg, id)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func scalar[T any](t *testing.T, st *store.Store, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := st.Pool().QueryRow(bg, sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// ---------------------------------------------------------------- migration

// The migration runs on a database that already holds players' history. It has to
// carry that history across: a back office that opened with every question showing
// "never asked" would be wrong on its first day.
func TestMigrationCarriesExistingHistoryAcross(t *testing.T) {
	st := testdb.Empty(t)

	// The database as it was before the back office: migrations 0001 to 0003.
	for _, name := range []string{"0001_init.sql", "0002_live_matches.sql", "0003_voice_cache.sql"} {
		body, err := os.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Pool().Exec(bg, string(body)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := st.Pool().Exec(bg, `
		CREATE TABLE schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
		INSERT INTO schema_migrations (name) VALUES ('0001_init.sql'), ('0002_live_matches.sql'), ('0003_voice_cache.sql')`); err != nil {
		t.Fatal(err)
	}

	// An old database: a starter question, an AI one, and a few rounds played.
	var cat, starter, ai, game, m1, m2 string
	q := func(dst *string, sql string, args ...any) {
		t.Helper()
		if err := st.Pool().QueryRow(bg, sql, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	q(&cat, `INSERT INTO categories (slug, name) VALUES ('food', 'Food') RETURNING id`)
	q(&starter, `INSERT INTO questions (category_id, prompt, prompt_norm, status, source)
	             VALUES ($1, 'Name a food, any food.', 'name a food any food', 'approved', 'seed') RETURNING id`, cat)
	q(&ai, `INSERT INTO questions (category_id, prompt, prompt_norm, status, source)
	        VALUES ($1, 'Name a drink people share.', 'name a drink people share', 'approved', 'ai') RETURNING id`, cat)
	q(&game, `INSERT INTO games (share_code, category_id, rounds, seed, question_ids)
	          VALUES ('OLDGAM', $1, 2, 1, ARRAY[$2::uuid, $3::uuid]) RETURNING id`, cat, starter, ai)
	q(&m1, `INSERT INTO matches (game_id, p1_name, p2_name) VALUES ($1, 'A', 'B') RETURNING id`, game)
	q(&m2, `INSERT INTO matches (game_id, p1_name, p2_name) VALUES ($1, 'A', 'B') RETURNING id`, game)
	for _, r := range []struct {
		match string
		no    int
		qid   string
		at    string
	}{
		{m1, 1, starter, "2026-10-01 10:00+00"},
		{m1, 2, ai, "2026-10-01 10:05+00"},
		{m2, 1, starter, "2026-10-09 18:30+00"},
	} {
		if _, err := st.Pool().Exec(bg,
			`INSERT INTO match_rounds (match_id, round_no, question_id, created_at) VALUES ($1, $2, $3, $4)`,
			r.match, r.no, r.qid, r.at); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.Migrate(bg, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("0004 on a database with history: %v", err)
	}

	asked := func(id string) (int, string) {
		var n int
		var last *time.Time
		if err := st.Pool().QueryRow(bg, `SELECT times_asked, last_asked_at FROM questions WHERE id = $1`, id).Scan(&n, &last); err != nil {
			t.Fatal(err)
		}
		if last == nil {
			return n, ""
		}
		return n, last.UTC().Format("2006-01-02 15:04")
	}
	if n, last := asked(starter); n != 2 || last != "2026-10-09 18:30" {
		t.Errorf("starter question: asked %d, last %q; want 2 and 2026-10-09 18:30", n, last)
	}
	if n, last := asked(ai); n != 1 || last != "2026-10-01 10:05" {
		t.Errorf("AI question: asked %d, last %q; want 1 and 2026-10-01 10:05", n, last)
	}

	if key := scalar[*string](t, st, `SELECT seed_key FROM questions WHERE id = $1`, starter); key == nil || *key != "food|name a food any food" {
		t.Errorf("the starter question's seed_key = %v", key)
	}
	if key := scalar[*string](t, st, `SELECT seed_key FROM questions WHERE id = $1`, ai); key != nil {
		t.Errorf("an AI question must not be given a seed_key, got %q", *key)
	}
	if region := scalar[string](t, st, `SELECT region FROM questions WHERE id = $1`, starter); region != "global" {
		t.Errorf("existing questions should be global, got %q", region)
	}
	if rev := scalar[int](t, st, `SELECT revision FROM questions WHERE id = $1`, starter); rev != 1 {
		t.Errorf("revision = %d", rev)
	}
	if same := scalar[bool](t, st, `SELECT edited_at = created_at FROM questions WHERE id = $1`, starter); !same {
		t.Error("a question nobody has edited should say it was last edited when it was created")
	}
}

func TestRegionMustBeGlobalOrACountryCode(t *testing.T) {
	e := newEnv(t)
	id := e.write(t, "Name something people carry to the market.")
	for _, bad := range []string{"ke", "KEN", "K", "", "Kenya", "K1"} {
		_, err := e.st.Pool().Exec(bg, `UPDATE questions SET region = $2 WHERE id = $1`, id, bad)
		if err == nil {
			t.Errorf("the database accepted region %q", bad)
		}
	}
	for _, ok := range []string{"global", "KE", "GB"} {
		if _, err := e.st.Pool().Exec(bg, `UPDATE questions SET region = $2 WHERE id = $1`, id, ok); err != nil {
			t.Errorf("region %q refused: %v", ok, err)
		}
	}
}

// ------------------------------------------------------------------- create

func TestCreateStoresABoardTheWayTheStarterBankDoes(t *testing.T) {
	e := newEnv(t)
	id := e.write(t, "Name something you would eat with ugali.", inRegion("KE"), func(q *editorial.QuestionInput) {
		q.Note = "From the Nation survey."
	})

	q := e.detail(t, id)
	if q.Source != "human" || q.Status != "approved" || q.Region != "KE" || q.Revision != 1 {
		t.Errorf("source=%s status=%s region=%s revision=%d", q.Source, q.Status, q.Region, q.Revision)
	}
	if q.Note != "From the Nation survey." {
		t.Errorf("note = %q", q.Note)
	}
	if q.CreatedBy == nil || q.CreatedBy.ID != e.user || q.CreatedBy.Name != "Dee Editor" {
		t.Errorf("createdBy = %+v", q.CreatedBy)
	}
	if q.Evidence != nil {
		t.Error("a question a person wrote has no AI evidence to show")
	}
	if len(q.Answers) != 5 || q.Answers[0].Text != "Alpha" || q.Answers[0].Points != 22 || q.Answers[4].Points != 10 {
		t.Errorf("answers = %+v", q.Answers)
	}

	// Recorded as a survey of 100: points are people out of a hundred.
	if n := scalar[int](t, e.st, `SELECT panel_size FROM questions WHERE id = $1`, id); n != 100 {
		t.Errorf("panel_size = %d", n)
	}
	// 22 + 19 + 16 + 13 + 10 = 80 of the 100 people asked.
	if c := scalar[float64](t, e.st, `SELECT panel_coverage::float8 FROM questions WHERE id = $1`, id); c < 0.799 || c > 0.801 {
		t.Errorf("panel_coverage = %v, want 0.80", c)
	}
	if n := scalar[int](t, e.st, `SELECT count(*) FROM answers WHERE question_id = $1 AND panel_count = points`, id); n != 5 {
		t.Errorf("%d of 5 answers record their points as their panel count", n)
	}
}

func TestSameWordingIsRefusedWithinACategoryButNotAcross(t *testing.T) {
	e := newEnv(t)
	music, err := e.st.CreateCategory(bg, "Music", "", "#ff4fa3")
	if err != nil {
		t.Fatal(err)
	}
	first := e.write(t, "Name something people sing in the shower.")

	in := editorial.QuestionInput{
		Category: e.food, Prompt: "name something people SING in the shower!!", Status: "draft",
	}
	in.Validate()
	if _, err := e.st.CreateQuestion(bg, in, e.user); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("same wording in the same category: err = %v, want ErrConflict", err)
	}

	in.Category = music.Slug
	if _, err := e.st.CreateQuestion(bg, in, e.user); err != nil {
		t.Fatalf("the same wording in another category is a different question: %v", err)
	}

	id, status, err := e.st.QuestionWith(bg, e.food, "Name something people sing in the shower.")
	if err != nil || id != first || status != "approved" {
		t.Errorf("QuestionWith = %q, %q, %v", id, status, err)
	}
}

func TestCreateWithAnUnknownCategory(t *testing.T) {
	e := newEnv(t)
	in := editorial.QuestionInput{Category: "nope", Prompt: "Name something people lose often."}
	in.Validate()
	if _, err := e.st.CreateQuestion(bg, in, e.user); !errors.Is(err, store.ErrNoCategory) {
		t.Fatalf("err = %v, want ErrNoCategory", err)
	}
}

// A question and its board are saved together or not at all. A question with no
// board would be served and crash a round.
func TestCreateIsAllOrNothing(t *testing.T) {
	e := newEnv(t)
	in := editorial.QuestionInput{
		Category: e.food, Prompt: "Name something that breaks on the way home.", Status: "approved",
		Answers: board(5),
	}
	in.Validate()
	in.Answers[3].Points = 70000 // does not fit the column; validation would have caught it
	if _, err := e.st.CreateQuestion(bg, in, e.user); err == nil {
		t.Fatal("expected the oversized points to fail")
	}
	page, err := e.st.ListQuestions(bg, store.QuestionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 {
		t.Fatalf("%d questions were left behind by a failed save", page.Total)
	}
}

func TestDeletingAnEditorKeepsTheirQuestions(t *testing.T) {
	e := newEnv(t)
	id := e.write(t, "Name something people keep in a drawer.")
	if _, err := e.st.Pool().Exec(bg, `DELETE FROM users WHERE id = $1`, e.user); err != nil {
		t.Fatal(err)
	}
	q := e.detail(t, id)
	if q.CreatedBy != nil {
		t.Errorf("createdBy = %+v, want none", q.CreatedBy)
	}
}

// ------------------------------------------------------------------- update

func TestUpdateRefusesAStaleRevision(t *testing.T) {
	e := newEnv(t)
	id := e.write(t, "Name something people do on a long bus ride.")

	mine := editorial.QuestionInput{
		Category: e.food, Prompt: "Name something people do on a long bus ride, mine.",
		Status: "approved", Answers: board(5), Revision: 1,
	}
	mine.Validate()
	theirs := mine
	theirs.Prompt = "Name something people do on a long bus ride, theirs."
	theirs.Validate()

	if err := e.st.UpdateQuestion(bg, id, theirs, e.user); err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpdateQuestion(bg, id, mine, e.user); !errors.Is(err, store.ErrStale) {
		t.Fatalf("a save from an old copy: err = %v, want ErrStale", err)
	}
	q := e.detail(t, id)
	if q.Prompt != theirs.Prompt || q.Revision != 2 {
		t.Errorf("the first save was lost: %q rev %d", q.Prompt, q.Revision)
	}

	mine.Revision = 2
	if err := e.st.UpdateQuestion(bg, id, mine, e.user); err != nil {
		t.Fatalf("a save from the current copy: %v", err)
	}
	if q := e.detail(t, id); q.Revision != 3 {
		t.Errorf("revision = %d, want 3", q.Revision)
	}
}

func TestUpdateOfAMissingQuestion(t *testing.T) {
	e := newEnv(t)
	in := editorial.QuestionInput{Category: e.food, Prompt: "Name something that is not there at all.", Revision: 1}
	in.Validate()
	err := e.st.UpdateQuestion(bg, "00000000-0000-0000-0000-000000000000", in, e.user)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestUpdateIntoAnotherQuestionsWordingIsAConflict(t *testing.T) {
	e := newEnv(t)
	e.write(t, "Name something people argue about at dinner.")
	other := e.write(t, "Name something people argue about on holiday.")

	in := editorial.QuestionInput{
		Category: e.food, Prompt: "Name something people argue about at dinner.", Status: "approved",
		Answers: board(5), Revision: 1,
	}
	in.Validate()
	if err := e.st.UpdateQuestion(bg, other, in, e.user); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if q := e.detail(t, other); q.Prompt != "Name something people argue about on holiday." || q.Revision != 1 {
		t.Errorf("a refused save changed the question: %q rev %d", q.Prompt, q.Revision)
	}
}

func TestUpdateKeepsTheRowOfAnyAnswerWhoseWordsSurvive(t *testing.T) {
	e := newEnv(t)
	id := e.write(t, "Name something found in every kitchen.", withAnswers(board(4)))

	ids := map[string]string{}
	rows, err := e.st.Pool().Query(bg, `SELECT text, id FROM answers WHERE question_id = $1`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var text, aid string
		if err := rows.Scan(&text, &aid); err != nil {
			t.Fatal(err)
		}
		ids[text] = aid
	}
	rows.Close()

	// Alpha 40, Bravo 35, Charlie 30, Delta 25  ->  Bravo and Alpha swap, Charlie goes,
	// Delta is reworded, Echo is new.
	in := editorial.QuestionInput{
		Category: e.food, Prompt: "Name something found in every kitchen.", Status: "approved", Revision: 1,
		Answers: []editorial.AnswerInput{
			{Text: "alpha", Points: 30}, // same words in another case: still the same answer
			{Text: "Bravo", Points: 45},
			{Text: "Delta force", Points: 10},
			{Text: "Echo", Points: 5},
		},
	}
	if problems := in.Validate(); len(problems) != 0 {
		t.Fatal(problems)
	}
	if err := e.st.UpdateQuestion(bg, id, in, e.user); err != nil {
		t.Fatal(err)
	}

	type row struct {
		ID     string
		Rank   int
		Points int
	}
	got := map[string]row{}
	rows, err = e.st.Pool().Query(bg, `SELECT text, id, rank, points FROM answers WHERE question_id = $1`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var text string
		var r row
		if err := rows.Scan(&text, &r.ID, &r.Rank, &r.Points); err != nil {
			t.Fatal(err)
		}
		got[text] = r
	}
	rows.Close()

	if len(got) != 4 {
		t.Fatalf("%d answers after the edit: %+v", len(got), got)
	}
	if got["Bravo"].ID != ids["Bravo"] || got["Bravo"].Rank != 1 || got["Bravo"].Points != 45 {
		t.Errorf("Bravo = %+v, original id %s", got["Bravo"], ids["Bravo"])
	}
	if got["alpha"].ID != ids["Alpha"] || got["alpha"].Rank != 2 || got["alpha"].Points != 30 {
		t.Errorf("alpha = %+v, original id %s", got["alpha"], ids["Alpha"])
	}
	for _, text := range []string{"Delta force", "Echo"} {
		for old, oldID := range ids {
			if got[text].ID == oldID {
				t.Errorf("%q reuses the row of %q", text, old)
			}
		}
	}
	if _, ok := got["Charlie"]; ok {
		t.Error("the removed answer is still on the board")
	}
	if q := e.detail(t, id); q.Answers[0].Text != "Bravo" || q.Answers[3].Text != "Echo" {
		t.Errorf("board order = %+v", q.Answers)
	}
}

// An AI-written board carries the evidence of a 60-person panel. Fixing a typo in
// the question leaves that true. Changing the numbers makes it false, and it must
// not be left standing next to them.
func TestEditingOnlyTheWordsLeavesTheBoardAndItsEvidenceAlone(t *testing.T) {
	e := newEnv(t)
	cat, _ := e.st.CategoryBySlug(bg, e.food)
	var id string
	if err := e.st.Pool().QueryRow(bg, `
		INSERT INTO questions (category_id, prompt, prompt_norm, status, source, panel_size, panel_coverage, quality_score, judge_scores)
		VALUES ($1, 'Name something the machine wrote.', 'name something the machine wrote', 'approved', 'ai', 60, 0.83, 3.5, '{"overall": 4}')
		RETURNING id`, cat.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for i, a := range []struct {
		text         string
		points, seen int
	}{{"One", 33, 20}, {"Two", 27, 16}, {"Three", 20, 12}, {"Four", 12, 7}} {
		if _, err := e.st.Pool().Exec(bg, `
			INSERT INTO answers (question_id, rank, text, points, panel_count, share)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, i+1, a.text, a.points, a.seen, float64(a.seen)/60); err != nil {
			t.Fatal(err)
		}
	}
	panelCounts := func() string {
		var out []string
		rows, _ := e.st.Pool().Query(bg, `SELECT panel_count::text FROM answers WHERE question_id = $1 ORDER BY rank`, id)
		defer rows.Close()
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}

	q := e.detail(t, id)
	if q.Evidence == nil || q.Evidence.PanelSize != 60 || q.Evidence.Judge["overall"] != float64(4) {
		t.Fatalf("evidence = %+v", q.Evidence)
	}

	in := editorial.QuestionInput{
		Category: e.food, Prompt: "Name something the machine wrote, fixed.", Status: "approved", Revision: 1,
		Answers: []editorial.AnswerInput{ans("One", 33), ans("Two", 27), ans("Three", 20), ans("Four", 12)},
	}
	in.Validate()
	if err := e.st.UpdateQuestion(bg, id, in, e.user); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, e.st, `SELECT panel_size FROM questions WHERE id = $1`, id); n != 60 {
		t.Errorf("a wording-only edit changed panel_size to %d", n)
	}
	if got := panelCounts(); got != "20,16,12,7" {
		t.Errorf("a wording-only edit rewrote the panel counts: %s", got)
	}

	in.Revision = 2
	in.Answers = []editorial.AnswerInput{ans("One", 40), ans("Two", 25), ans("Three", 20), ans("Four", 10)}
	in.Validate()
	if err := e.st.UpdateQuestion(bg, id, in, e.user); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, e.st, `SELECT panel_size FROM questions WHERE id = $1`, id); n != 100 {
		t.Errorf("after the numbers changed, panel_size = %d, want 100", n)
	}
	if got := panelCounts(); got != "40,25,20,10" {
		t.Errorf("panel counts = %s, want them to follow the new points", got)
	}
	if c := scalar[float64](t, e.st, `SELECT panel_coverage::float8 FROM questions WHERE id = $1`, id); c < 0.949 || c > 0.951 {
		t.Errorf("coverage = %v, want 0.95", c)
	}
	if src := scalar[string](t, e.st, `SELECT source::text FROM questions WHERE id = $1`, id); src != "ai" {
		t.Errorf("an edit must not rewrite where a question came from: %s", src)
	}
}

// ------------------------------------------------------------------- listing

func TestListFiltersSortsAndCounts(t *testing.T) {
	e := newEnv(t)
	music, _ := e.st.CreateCategory(bg, "Music", "", "#ff4fa3")

	draft := e.write(t, "Name something people burn while cooking.", withStatus("draft"))
	ugali := e.write(t, "Name something people eat with ugali.", inRegion("KE"))
	song := e.write(t, "Name a song everybody knows the words to.", inCategory(music.Slug))
	retired := e.write(t, "Name a band your parents loved.", inCategory(music.Slug), inRegion("NG"), withStatus("retired"))
	juice := e.write(t, "Name something that comes in a carton.", withAnswers([]editorial.AnswerInput{
		ans("100% juice", 40), ans("Milk", 30), ans("Eggs", 20), ans("Soup", 10),
	}))
	_ = draft
	_ = retired

	// An AI question waiting for review.
	cat, _ := e.st.CategoryBySlug(bg, e.food)
	if _, err := e.st.Pool().Exec(bg, `
		INSERT INTO questions (category_id, prompt, prompt_norm, status, source)
		VALUES ($1, 'Name a thing a robot suggested.', 'name a thing a robot suggested', 'review', 'ai')`, cat.ID); err != nil {
		t.Fatal(err)
	}

	user2, _ := e.st.CreateGuest(bg, "Second", 0)
	win := 0
	for range 5 {
		e.play(t, ugali, e.food, e.user, nil, &win)
	}
	for range 2 {
		e.play(t, song, music.Slug, e.user, &user2.ID, &win)
	}

	list := func(f store.QuestionFilter) store.QuestionPage {
		t.Helper()
		p, err := e.st.ListQuestions(bg, f)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	ids := func(p store.QuestionPage) []string {
		var out []string
		for _, it := range p.Items {
			out = append(out, it.ID)
		}
		return out
	}

	all := list(store.QuestionFilter{})
	if all.Total != 6 || len(all.Items) != 6 {
		t.Fatalf("total = %d, items = %d, want 6", all.Total, len(all.Items))
	}

	live := list(store.QuestionFilter{Statuses: []string{"approved"}})
	if live.Total != 3 {
		t.Errorf("live = %d, want 3", live.Total)
	}
	// The status tabs say what is behind them whichever tab is open.
	if live.Counts["approved"] != 3 || live.Counts["draft"] != 1 || live.Counts["review"] != 1 || live.Counts["retired"] != 1 {
		t.Errorf("counts = %v", live.Counts)
	}
	foodLive := list(store.QuestionFilter{Statuses: []string{"approved"}, Category: e.food})
	if foodLive.Total != 2 || foodLive.Counts["draft"] != 1 || foodLive.Counts["retired"] != 0 {
		t.Errorf("food: total %d counts %v", foodLive.Total, foodLive.Counts)
	}

	if p := list(store.QuestionFilter{Region: "KE"}); p.Total != 1 || p.Items[0].ID != ugali {
		t.Errorf("KE = %v", ids(p))
	}
	if p := list(store.QuestionFilter{Region: "global"}); p.Total != 4 {
		t.Errorf("global = %d, want 4", p.Total)
	}
	if p := list(store.QuestionFilter{Source: "ai"}); p.Total != 1 {
		t.Errorf("ai = %d", p.Total)
	}
	if p := list(store.QuestionFilter{Source: "human"}); p.Total != 5 {
		t.Errorf("human = %d", p.Total)
	}

	if p := list(store.QuestionFilter{Usage: "fresh", Statuses: []string{"approved"}}); p.Total != 1 || p.Items[0].ID != juice {
		t.Errorf("fresh live = %v", ids(p))
	}
	if p := list(store.QuestionFilter{Usage: "recent"}); p.Total != 2 {
		t.Errorf("asked recently = %d, want 2", p.Total)
	}
	if _, err := e.st.Pool().Exec(bg, `UPDATE questions SET last_asked_at = now() - interval '40 days' WHERE id = $1`, song); err != nil {
		t.Fatal(err)
	}
	if p := list(store.QuestionFilter{Usage: "idle"}); p.Total != 1 || p.Items[0].ID != song {
		t.Errorf("idle = %v", ids(p))
	}

	// Search reads the question and the answers, case-blind. It is not a pattern:
	// a percent sign finds the answer that has one, and nothing else.
	if p := list(store.QuestionFilter{Search: "UGALI"}); p.Total != 1 || p.Items[0].ID != ugali {
		t.Errorf("search ugali = %v", ids(p))
	}
	if p := list(store.QuestionFilter{Search: "milk"}); p.Total != 1 || p.Items[0].ID != juice {
		t.Errorf("search an answer = %v", ids(p))
	}
	if p := list(store.QuestionFilter{Search: "%"}); p.Total != 1 || p.Items[0].ID != juice {
		t.Errorf("search for a percent sign matched %d questions, want only the one with one", p.Total)
	}
	if p := list(store.QuestionFilter{Search: "_"}); p.Total != 0 {
		t.Errorf("an underscore matched %d questions", p.Total)
	}

	byAsked := list(store.QuestionFilter{Sort: "asked", Desc: true})
	if got := ids(byAsked); got[0] != ugali || got[1] != song {
		t.Errorf("most asked first = %v", got)
	}
	// Ascending puts what was never asked first: the likeliest to be forgotten.
	byLast := list(store.QuestionFilter{Sort: "last_asked"})
	if byLast.Items[0].TimesAsked != 0 || byLast.Items[len(byLast.Items)-1].ID != ugali {
		t.Errorf("least recently asked first = %v", ids(byLast))
	}
	if first := list(store.QuestionFilter{Sort: "prompt"}).Items[0].Prompt; first != "Name a band your parents loved." {
		t.Errorf("alphabetical first = %q", first)
	}

	page := list(store.QuestionFilter{Sort: "prompt", Limit: 2, Offset: 2})
	if page.Total != 6 || len(page.Items) != 2 {
		t.Errorf("page: total %d, items %d", page.Total, len(page.Items))
	}
	// An unknown sort falls back to something safe rather than reaching the SQL.
	if _, err := e.st.ListQuestions(bg, store.QuestionFilter{Sort: "1; DROP TABLE questions"}); err != nil {
		t.Errorf("a hostile sort key: %v", err)
	}

	it := byAsked.Items[0]
	if it.TimesAsked != 5 || it.TimesSolved != 5 || it.LastAskedAt == nil || it.AnswerCount != 5 || it.TopAnswer != "Alpha" ||
		it.Category.Name != "Food & Drink" || it.EditedBy != "Dee Editor" {
		t.Errorf("list row = %+v", it)
	}
}

// ---------------------------------------------------------------------- bulk

func TestBulkUpdate(t *testing.T) {
	e := newEnv(t)
	music, _ := e.st.CreateCategory(bg, "Music", "", "#ff4fa3")

	short := e.write(t, "Name something that is only half written.", withStatus("draft"), withAnswers(board(2)))
	full := e.write(t, "Name something that is ready to go out.", withStatus("draft"))
	missing := "00000000-0000-0000-0000-000000000000"

	res, err := e.st.BulkUpdate(bg, []string{short, full, missing}, store.BulkChange{Status: "approved"}, e.user)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || len(res.Skipped) != 2 {
		t.Fatalf("result = %+v", res)
	}
	reasons := map[string]string{}
	for _, s := range res.Skipped {
		reasons[s.ID] = s.Reason
	}
	if !strings.Contains(reasons[short], "at least 4 answers") || !strings.Contains(reasons[missing], "No longer exists") {
		t.Errorf("reasons = %v", reasons)
	}
	if e.detail(t, full).Status != "approved" || e.detail(t, short).Status != "draft" {
		t.Error("the questions that could go live should have; the one that could not should not")
	}

	// Several changes at once, and an empty field means "leave it alone".
	if _, err := e.st.BulkUpdate(bg, []string{full}, store.BulkChange{Region: "KE", Difficulty: "hard"}, e.user); err != nil {
		t.Fatal(err)
	}
	q := e.detail(t, full)
	if q.Region != "KE" || q.Difficulty != "hard" || q.Status != "approved" || q.Revision != 3 {
		t.Errorf("after: region=%s difficulty=%s status=%s revision=%d", q.Region, q.Difficulty, q.Status, q.Revision)
	}

	// Moving to a category that already has the wording is skipped, not an error.
	twin := e.write(t, "Name something that is ready to go out.", inCategory(music.Slug))
	res, err = e.st.BulkUpdate(bg, []string{full}, store.BulkChange{Category: music.Slug}, e.user)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 0 || len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Reason, "twin in Music") {
		t.Errorf("move onto a twin: %+v", res)
	}
	if e.detail(t, full).Category.Slug != e.food {
		t.Error("the question moved anyway")
	}
	_ = twin

	if _, err := e.st.BulkUpdate(bg, []string{full}, store.BulkChange{Category: "nowhere"}, e.user); !errors.Is(err, store.ErrNoCategory) {
		t.Errorf("unknown target category: %v", err)
	}

	// Archiving is a status change like any other, and leaves the question there.
	if res, _ := e.st.BulkUpdate(bg, []string{full}, store.BulkChange{Status: "retired"}, e.user); res.Updated != 1 {
		t.Errorf("archive: %+v", res)
	}
	if e.detail(t, full).Status != "retired" {
		t.Error("not archived")
	}
}

// ------------------------------------------------------------------- similar

func TestSimilarQuestionsFindsRewordingsAndNothingElse(t *testing.T) {
	st := testdb.New(t)
	if _, err := seed.Load(bg, st.Pool(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}

	// A rewording of a starter question is found, with its category.
	got, err := st.SimilarQuestions(bg, "Name something people forget when they go out of the house.", "", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].Prompt != "Name something people forget when they leave the house." {
		t.Fatalf("a rewording was not found: %+v", got)
	}
	if got[0].Category != "Everyday Life" || got[0].Status != "approved" || got[0].Similarity < store.SimilarityFloor {
		t.Errorf("match = %+v", got[0])
	}

	// Excluding the question being edited keeps it from matching itself.
	own := got[0].ID
	got, _ = st.SimilarQuestions(bg, "Name something people forget when they leave the house.", own, 5)
	for _, g := range got {
		if g.ID == own {
			t.Error("a question was offered as a duplicate of itself")
		}
	}

	if got, _ := st.SimilarQuestions(bg, "Name a planet in the solar system that has rings.", "", 5); len(got) != 0 {
		t.Errorf("unrelated wording matched: %+v", got)
	}
	if got, _ := st.SimilarQuestions(bg, "   !!! ", "", 5); len(got) != 0 {
		t.Errorf("an empty prompt matched: %+v", got)
	}

	// The floor has to sit above every pair of different questions that exist, or an
	// editor is told that unrelated questions are repeats and stops trusting the
	// warning. Prompts that merely open the same way ("Name something people ...")
	// score well below it.
	var highest float64
	var a, b string
	if err := st.Pool().QueryRow(bg, `
		SELECT similarity(x.prompt_norm, y.prompt_norm)::float8, x.prompt, y.prompt
		  FROM questions x JOIN questions y ON x.id < y.id
		 ORDER BY 1 DESC LIMIT 1`).Scan(&highest, &a, &b); err != nil {
		t.Fatal(err)
	}
	t.Logf("most alike pair in the starter bank: %.2f\n  %s\n  %s", highest, a, b)
	if highest >= store.SimilarityFloor {
		t.Errorf("two different starter questions score %.2f, at or above the %.2f floor", highest, store.SimilarityFloor)
	}
}

// ---------------------------------------------------------------- categories

func TestCategories(t *testing.T) {
	e := newEnv(t)

	a, err := e.st.CreateCategory(bg, "Music & Dance", "Songs", "#ff4fa3")
	if err != nil || a.Slug != "music-dance" || a.Name != "Music & Dance" || !a.Active || a.Live != 0 {
		t.Fatalf("created = %+v, %v", a, err)
	}
	b, err := e.st.CreateCategory(bg, "Music Dance", "", "#111111")
	if err != nil || b.Slug != "music-dance-2" {
		t.Fatalf("a name that makes an existing slug should get a number: %+v, %v", b, err)
	}
	c, err := e.st.CreateCategory(bg, "музыка", "", "#222222")
	if err != nil || c.Slug != "category" {
		t.Fatalf("a name with nothing to make a slug from: %+v, %v", c, err)
	}

	// New categories go to the end, in the order they were made.
	list, _ := e.st.AdminCategories(bg)
	var slugs []string
	for _, x := range list {
		slugs = append(slugs, x.Slug)
	}
	if strings.Join(slugs, ",") != e.food+",music-dance,music-dance-2,category" {
		t.Errorf("order = %v", slugs)
	}

	// Partial update: only the fields given change.
	name := "Dance"
	if err := e.st.UpdateCategory(bg, a.Slug, store.CategoryUpdate{Name: &name}); err != nil {
		t.Fatal(err)
	}
	got, _ := e.st.AdminCategory(bg, a.Slug)
	if got.Name != "Dance" || got.Tagline != "Songs" || got.Accent != "#ff4fa3" || got.Slug != "music-dance" {
		t.Errorf("after rename = %+v", got)
	}
	if err := e.st.UpdateCategory(bg, "nope", store.CategoryUpdate{Name: &name}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown slug: %v", err)
	}

	// "Live" and "playable" differ once a question is written for one country: it is live,
	// and the game cannot ask it yet. A category's readiness depends on the second.
	e.write(t, "Name something to dance to at a wedding.", inCategory(a.Slug))
	e.write(t, "Name a dance people do at a Kenyan wedding.", inCategory(a.Slug), inRegion("KE"))
	if got, _ := e.st.AdminCategory(bg, a.Slug); got.Live != 2 || got.Playable != 1 {
		t.Errorf("live %d, playable %d; want 2 and 1", got.Live, got.Playable)
	}
	off := false
	if err := e.st.UpdateCategory(bg, a.Slug, store.CategoryUpdate{Active: &off}); err != nil {
		t.Fatal(err)
	}
	players, _ := e.st.Categories(bg, "")
	for _, p := range players {
		if p.Slug == a.Slug {
			t.Error("a hidden category is shown to players")
		}
	}
	if got, _ := e.st.AdminCategory(bg, a.Slug); got.Active || got.Live != 2 {
		t.Errorf("hidden category in the back office = %+v", got)
	}

	// Reordering needs every category, once.
	if err := e.st.ReorderCategories(bg, []string{"category", e.food}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an incomplete order: %v", err)
	}
	if err := e.st.ReorderCategories(bg, []string{e.food, e.food, "category", "music-dance"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a repeated slug: %v", err)
	}
	want := []string{"category", "music-dance-2", e.food, "music-dance"}
	if err := e.st.ReorderCategories(bg, want); err != nil {
		t.Fatal(err)
	}
	list, _ = e.st.AdminCategories(bg)
	slugs = nil
	for _, x := range list {
		slugs = append(slugs, x.Slug)
	}
	if strings.Join(slugs, ",") != strings.Join(want, ",") {
		t.Errorf("order after reorder = %v, want %v", slugs, want)
	}
}

// -------------------------------------------------------------------- asking

func TestARoundIsCountedOnceWhoeverWritesItHowManyTimes(t *testing.T) {
	e := newEnv(t)
	id := e.write(t, "Name something people check before leaving.")
	cat, _ := e.st.CategoryBySlug(bg, e.food)

	game, err := e.st.CreateGame(bg, store.NewGame{
		ShareCode: "COUNT1", CategoryID: cat.ID, Rounds: 2, Seed: 1, QuestionIDs: []string{id}, Config: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	p1 := e.user
	m, err := e.st.CreateMatch(bg, store.NewMatch{
		GameID: game.ID, HostID: &p1, P1User: &p1, P1Name: "A", P2Name: "B", P2IsBot: true, Mode: "bot",
	})
	if err != nil {
		t.Fatal(err)
	}

	stats := func() (asked, solved int, last *time.Time) {
		q := e.detail(t, id)
		return q.Stats.TimesAsked, q.Stats.TimesSolved, q.Stats.LastAskedAt
	}
	if a, s, l := stats(); a != 0 || s != 0 || l != nil {
		t.Fatalf("a new question has been asked %d times", a)
	}

	// Nobody got it: asked, not solved.
	round := store.RoundResult{MatchID: m.ID, RoundNo: 1, QuestionID: id, P1Score: 0}
	if err := e.st.CloseRound(bg, round); err != nil {
		t.Fatal(err)
	}
	if a, s, l := stats(); a != 1 || s != 0 || l == nil {
		t.Errorf("after a round nobody won: asked %d, solved %d, last %v", a, s, l)
	}

	// The same round written again, now with a winner (a retry): the result is
	// updated and nothing is counted twice.
	win := 1
	round.Winner = &win
	round.Points = 30
	if err := e.st.CloseRound(bg, round); err != nil {
		t.Fatal(err)
	}
	if a, s, _ := stats(); a != 1 || s != 0 {
		t.Errorf("a repeated write changed the counters: asked %d, solved %d", a, s)
	}
	if pts := scalar[int](t, e.st, `SELECT points FROM match_rounds WHERE match_id = $1 AND round_no = 1`, m.ID); pts != 30 {
		t.Errorf("the repeated write should still update the result; points = %d", pts)
	}

	// A different round of the same question is a second ask, and a win.
	round.RoundNo = 2
	if err := e.st.CloseRound(bg, round); err != nil {
		t.Fatal(err)
	}
	if a, s, _ := stats(); a != 2 || s != 1 {
		t.Errorf("a second round: asked %d, solved %d, want 2 and 1", a, s)
	}
}

// -------------------------------------------------------------------- overview

func TestOverview(t *testing.T) {
	e := newEnv(t)
	music, _ := e.st.CreateCategory(bg, "Music", "", "#ff4fa3")
	hidden, _ := e.st.CreateCategory(bg, "Hidden", "", "#444444")
	off := false
	_ = e.st.UpdateCategory(bg, hidden.Slug, store.CategoryUpdate{Active: &off})

	q1 := e.write(t, "Name something people lose at the beach.")
	q2 := e.write(t, "Name something eaten at a Nairobi wedding.", inRegion("KE"))
	e.write(t, "Name a song for a long drive.", inCategory(music.Slug))
	e.write(t, "Name something still being drafted.", withStatus("draft"))

	u1 := e.user
	u2r, _ := e.st.CreateGuest(bg, "Other", 0)
	u2 := u2r.ID
	win := 0
	e.play(t, q1, e.food, u1, nil, &win) // u1, first time
	e.play(t, q1, e.food, u1, nil, &win) // u1 again: a repeat
	e.play(t, q2, e.food, u1, &u2, &win) // two people, each seeing it for the first time

	// A two-tab match between one person and themselves is one player, not two.
	e.play(t, q2, e.food, u1, &u1, &win)

	o, err := e.st.Overview(bg)
	if err != nil {
		t.Fatal(err)
	}

	tot := o.Totals
	if tot.Live != 3 || tot.Fresh != 1 || tot.Drafts != 1 || tot.Review != 0 || tot.Retired != 0 {
		t.Errorf("totals = %+v", tot)
	}
	if tot.Asked != 4 {
		t.Errorf("rounds in the window = %d, want 4", tot.Asked)
	}
	if tot.Added != 4 {
		t.Errorf("added in the window = %d, want 4 (everything written just now)", tot.Added)
	}

	// u1 q1, u1 q1 (repeat), u1 q2, u2 q2, then the self-play round counts u1 once,
	// and u1 has seen q2 before, so that is a repeat too.
	// Four rounds were played, but a round between two people puts its question to both
	// of them, so five questions were put to players.
	if o.Repeats.Asked != 5 || o.Repeats.Repeats != 2 {
		t.Errorf("repeats = %+v, want 2 of 5", o.Repeats)
	}
	if o.Totals.Asked >= o.Repeats.Asked {
		t.Errorf("%d rounds should be fewer than the %d questions put to players", o.Totals.Asked, o.Repeats.Asked)
	}

	if len(o.Categories) != 3 {
		t.Fatalf("categories = %d", len(o.Categories))
	}
	f := o.Categories[0]
	if f.Slug != e.food || f.Live != 2 || f.Fresh != 0 || f.Drafts != 1 || f.Asked != 4 || f.AskedTotal != 4 ||
		f.Regions["global"] != 1 || f.Regions["KE"] != 1 {
		t.Errorf("food = %+v", f)
	}
	if m := o.Categories[1]; m.Slug != music.Slug || m.Live != 1 || m.Fresh != 1 || m.Asked != 0 {
		t.Errorf("music = %+v", m)
	}
	if h := o.Categories[2]; h.Active || h.Live != 0 {
		t.Errorf("hidden = %+v", h)
	}

	if len(o.Regions) != 2 || o.Regions[0].Region != "global" || o.Regions[0].Live != 2 || o.Regions[1].Region != "KE" {
		t.Errorf("regions = %+v", o.Regions)
	}
	// One Kenyan question is not a choice worth offering players yet, and Global never is.
	if o.OfferedMin != store.MinOfferedQuestions || o.Regions[0].Offered || o.Regions[1].Offered {
		t.Errorf("offered: min %d, regions %+v", o.OfferedMin, o.Regions)
	}

	if len(o.Activity) != 28 {
		t.Fatalf("activity days = %d, want 28", len(o.Activity))
	}
	today := time.Now().UTC().Format("2006-01-02")
	yesterday := time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02")
	if last := o.Activity[27]; (last.Day != today && last.Day != yesterday) || last.Asked != 4 {
		t.Errorf("last day = %+v", last)
	}
	if o.Activity[0].Asked != 0 {
		t.Errorf("a day nothing was played should read zero, got %+v", o.Activity[0])
	}

	if len(o.MostAsked) == 0 || o.MostAsked[0].ID != q1 && o.MostAsked[0].ID != q2 || o.MostAsked[0].TimesAsked != 2 {
		t.Errorf("most asked = %+v", o.MostAsked)
	}
	if len(o.Recent) != 4 {
		t.Errorf("recent = %d, want 4", len(o.Recent))
	}
}

// The back office says which regions the game offers, and it must be the game's own answer:
// an editor told "offered" who then finds players are not offered it has been misled.
func TestOverviewSaysWhichRegionsThePlayersAreOffered(t *testing.T) {
	e := newEnv(t)
	hidden, err := e.st.CreateCategory(bg, "Hidden", "", "#33aaff")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range wordings[:store.MinOfferedQuestions] {
		e.write(t, p, inRegion("KE"))
	}
	for _, p := range wordings[:store.MinOfferedQuestions-1] {
		e.write(t, p, inRegion("NG"), inCategory(hidden.Slug))
	}
	e.write(t, wordings[store.MinOfferedQuestions], inRegion("NG"), inCategory(hidden.Slug))
	e.write(t, wordings[7], inCategory(hidden.Slug)) // something for everyone

	offered := func() map[string]bool {
		t.Helper()
		o, err := e.st.Overview(bg)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, r := range o.Regions {
			out[r.Region] = r.Offered
		}
		return out
	}
	want := func(got map[string]bool, region string, w bool) {
		t.Helper()
		if v, ok := got[region]; !ok || v != w {
			t.Errorf("region %s offered = %v (present %v), want %v; all: %v", region, v, ok, w, got)
		}
	}

	got := offered()
	want(got, "KE", true)
	want(got, "NG", true)
	want(got, "global", false)

	// Hide the category all of Nigeria's questions are in: they are still live, and
	// still counted, but the game no longer offers them.
	off := false
	if err := e.st.UpdateCategory(bg, hidden.Slug, store.CategoryUpdate{Active: &off}); err != nil {
		t.Fatal(err)
	}
	got = offered()
	want(got, "NG", false)
	want(got, "KE", true)

	// And it is the game's own list it agrees with, not a second opinion.
	list, err := e.st.OfferedRegions(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Code != "KE" {
		t.Errorf("the game offers %+v", list)
	}
}

func TestOverviewOnAnEmptyBankIsNotAnError(t *testing.T) {
	st := testdb.New(t)
	o, err := st.Overview(bg)
	if err != nil {
		t.Fatal(err)
	}
	if o.Totals.Live != 0 || o.Repeats.Asked != 0 || len(o.Activity) != 28 {
		t.Errorf("overview = %+v", o)
	}
}
