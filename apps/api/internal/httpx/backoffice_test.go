package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dennisobel/gameshow/apps/api/internal/auth"
	"github.com/dennisobel/gameshow/apps/api/internal/config"
	"github.com/dennisobel/gameshow/apps/api/internal/httpx"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
	"github.com/dennisobel/gameshow/apps/api/internal/testdb"
)

// These drive the real router, real auth and a real Postgres (see package
// testdb) and skip without one.

const (
	editorEmail    = "po@example.com"
	editorPassword = "correct horse battery"
)

type harness struct {
	t      *testing.T
	st     *store.Store
	h      http.Handler
	editor string // an editor's access token
	player string // an ordinary player's access token

	playerID string // that player's user id
}

type reply struct {
	Status int
	Header http.Header
	Body   map[string]any
	Raw    []byte
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st := testdb.New(t)
	cfg := config.Config{
		Env:             "test",
		JWTSecret:       []byte("test-secret-test-secret-test-secret-0123456789"),
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: time.Hour,
		AIServiceURL:    "http://127.0.0.1:1",
	}
	hash, err := auth.HashPassword(editorPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertStaff(context.Background(), editorEmail, hash, "Pat Owner", "editor"); err != nil {
		t.Fatal(err)
	}
	h := httpx.New(cfg, st, slog.New(slog.DiscardHandler)).Handler()
	hn := &harness{t: t, st: st, h: h}

	login := hn.do("POST", "/v1/auth/login", "", map[string]any{"email": editorEmail, "password": editorPassword})
	if login.Status != 200 {
		t.Fatalf("editor login: %d %s", login.Status, login.Raw)
	}
	hn.editor = login.Body["accessToken"].(string)

	guest := hn.do("POST", "/v1/auth/guest", "", map[string]any{"displayName": "Player"})
	if guest.Status != 201 {
		t.Fatalf("guest: %d %s", guest.Status, guest.Raw)
	}
	hn.player = guest.Body["accessToken"].(string)
	hn.playerID = guest.Body["user"].(map[string]any)["id"].(string)
	return hn
}

func (h *harness) do(method, path, token string, body any) reply {
	h.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			h.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	out := reply{Status: rec.Code, Header: rec.Header(), Raw: rec.Body.Bytes()}
	if len(out.Raw) > 0 {
		_ = json.Unmarshal(out.Raw, &out.Body)
	}
	return out
}

func (h *harness) ed(method, path string, body any) reply { return h.do(method, path, h.editor, body) }

func ans(text string, points int) map[string]any {
	return map[string]any{"text": text, "points": points}
}

func question(category, prompt string, extra map[string]any) map[string]any {
	q := map[string]any{
		"category": category, "prompt": prompt, "difficulty": "easy", "status": "approved",
		"answers": []any{ans("Alpha", 30), ans("Bravo", 24), ans("Charlie", 18), ans("Delta", 12), ans("Echo", 6)},
	}
	for k, v := range extra {
		q[k] = v
	}
	return q
}

func (h *harness) category(name string) string {
	h.t.Helper()
	r := h.ed("POST", "/v1/admin/categories", map[string]any{"name": name})
	if r.Status != 201 {
		h.t.Fatalf("create category %q: %d %s", name, r.Status, r.Raw)
	}
	return r.Body["slug"].(string)
}

func (h *harness) write(category, prompt string, extra map[string]any) string {
	h.t.Helper()
	r := h.ed("POST", "/v1/admin/questions", question(category, prompt, extra))
	if r.Status != 201 {
		h.t.Fatalf("create %q: %d %s", prompt, r.Status, r.Raw)
	}
	return r.Body["id"].(string)
}

func list(r reply) []map[string]any {
	items, _ := r.Body["items"].([]any)
	out := make([]map[string]any, len(items))
	for i, it := range items {
		out[i] = it.(map[string]any)
	}
	return out
}

// -------------------------------------------------------------------- access

func TestTheBackOfficeIsForStaffOnly(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	id := h.write(food, "Name something people burn while cooking.", nil)

	endpoints := []struct {
		method, path string
		body         any
	}{
		{"GET", "/v1/admin/overview", nil},
		{"GET", "/v1/admin/regions", nil},
		{"GET", "/v1/admin/questions", nil},
		{"POST", "/v1/admin/questions", question(food, "Name something else people burn.", nil)},
		{"GET", "/v1/admin/questions/similar?prompt=name+something+people+burn", nil},
		{"POST", "/v1/admin/questions/bulk", map[string]any{"ids": []string{id}, "region": "KE"}},
		{"GET", "/v1/admin/questions/" + id, nil},
		{"PUT", "/v1/admin/questions/" + id, question(food, "Name something people burn while cooking.", map[string]any{"revision": 1})},
		{"GET", "/v1/admin/categories", nil},
		{"POST", "/v1/admin/categories", map[string]any{"name": "Music"}},
		{"PUT", "/v1/admin/categories/order", map[string]any{"slugs": []string{food}}},
		{"PATCH", "/v1/admin/categories/" + food, map[string]any{"name": "Cooking"}},
	}
	for _, e := range endpoints {
		name := e.method + " " + e.path
		if r := h.do(e.method, e.path, "", e.body); r.Status != 401 {
			t.Errorf("%s with no token: %d, want 401", name, r.Status)
		}
		if r := h.do(e.method, e.path, h.player, e.body); r.Status != 403 {
			t.Errorf("%s as a player: %d, want 403", name, r.Status)
		}
		if r := h.do(e.method, e.path, h.editor, e.body); r.Status == 401 || r.Status == 403 || r.Status == 404 || r.Status >= 500 {
			t.Errorf("%s as an editor: %d %s", name, r.Status, r.Raw)
		}
	}
}

func TestStaffResponsesAreNeverCached(t *testing.T) {
	h := newHarness(t)
	for _, path := range []string{"/v1/admin/overview", "/v1/admin/questions", "/v1/admin/categories"} {
		if cc := h.ed("GET", path, nil).Header.Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s: Cache-Control = %q", path, cc)
		}
	}
}

// Nobody can make themselves an editor by asking. The role is set in the
// database, by whoever runs the server.
func TestRegisteringNeverMakesAnEditor(t *testing.T) {
	h := newHarness(t)
	if r := h.do("POST", "/v1/auth/register", "", map[string]any{
		"email": "sneaky@example.com", "password": "a long enough password", "displayName": "Sneaky", "role": "admin",
	}); r.Status != 400 {
		t.Errorf("registering with a role: %d, want 400 (unknown field)", r.Status)
	}
	r := h.do("POST", "/v1/auth/register", "", map[string]any{
		"email": "honest@example.com", "password": "a long enough password", "displayName": "Honest",
	})
	if r.Status != 201 {
		t.Fatalf("register: %d %s", r.Status, r.Raw)
	}
	if role := r.Body["user"].(map[string]any)["role"]; role != "player" {
		t.Errorf("a new account's role is %v", role)
	}
	if r := h.do("GET", "/v1/admin/overview", r.Body["accessToken"].(string), nil); r.Status != 403 {
		t.Errorf("a new account reached the back office: %d", r.Status)
	}
}

// ------------------------------------------------------------ the whole point

// The requirement in one test: an editor writes questions, and the game draws its
// rounds from them. Nothing else in the bank is involved.
func TestQuestionsAnEditorWritesAreTheOnesPlayersGet(t *testing.T) {
	h := newHarness(t)
	cat := h.category("Nairobi Life")

	prompts := []string{
		"Name something people carry in a Nairobi matatu.",
		"Name a reason people give for being late to a meeting.",
		"Name something you smell at a roadside kiosk.",
		"Name a thing people argue about at a wedding.",
		"Name something people always forget to charge.",
		"Name something found in every Nairobi kitchen.",
		"Name a place people go on a rainy Sunday.",
	}
	published := map[string]bool{}
	for _, p := range prompts {
		h.write(cat, p, nil)
		published[p] = true
	}
	// A draft is the editor's business, not the players'.
	draftPrompt := "Name something that is still only a draft."
	h.write(cat, draftPrompt, map[string]any{"status": "draft"})

	// Players see the category, with a count that leaves out the draft.
	cats := h.do("GET", "/v1/categories", "", nil)
	var found bool
	for _, c := range cats.Body["categories"].([]any) {
		c := c.(map[string]any)
		if c["slug"] == cat {
			found = true
			if c["questionCount"] != float64(len(prompts)) {
				t.Errorf("questionCount = %v, want %d", c["questionCount"], len(prompts))
			}
		}
	}
	if !found {
		t.Fatal("the new category is not offered to players")
	}

	spin := h.do("POST", "/v1/games", h.player, map[string]any{"category": cat, "rounds": 5})
	if spin.Status != 201 {
		t.Fatalf("spin: %d %s", spin.Status, spin.Raw)
	}
	game := h.do("GET", "/v1/games/"+spin.Body["code"].(string), "", nil)
	rounds := game.Body["rounds"].([]any)
	if len(rounds) != 5 {
		t.Fatalf("a game has %d rounds, want 5", len(rounds))
	}
	for _, r := range rounds {
		p := r.(map[string]any)["prompt"].(string)
		if !published[p] {
			t.Errorf("a round asks %q, which the editor did not publish", p)
		}
		if p == draftPrompt {
			t.Error("a draft was played")
		}
	}

	// Archive one and it leaves play; the rest of the bank still serves a game.
	var firstID string
	for _, it := range list(h.ed("GET", "/v1/admin/questions?status=approved&category="+cat, nil)) {
		if it["prompt"] == prompts[0] {
			firstID = it["id"].(string)
		}
	}
	if r := h.ed("POST", "/v1/admin/questions/bulk", map[string]any{"ids": []string{firstID}, "status": "retired"}); r.Status != 200 {
		t.Fatalf("archive: %d %s", r.Status, r.Raw)
	}
	for range 10 {
		spin := h.do("POST", "/v1/games", h.player, map[string]any{"category": cat, "rounds": 5})
		if spin.Status != 201 {
			t.Fatalf("spin after archiving: %d %s", spin.Status, spin.Raw)
		}
		game := h.do("GET", "/v1/games/"+spin.Body["code"].(string), "", nil)
		for _, r := range game.Body["rounds"].([]any) {
			if r.(map[string]any)["prompt"] == prompts[0] {
				t.Fatal("an archived question was played")
			}
		}
	}

	// With too few left, the category says so instead of serving a short game.
	for _, it := range list(h.ed("GET", "/v1/admin/questions?status=approved&category="+cat, nil)) {
		if it["prompt"] != prompts[1] {
			h.ed("POST", "/v1/admin/questions/bulk", map[string]any{"ids": []string{it["id"].(string)}, "status": "retired"})
		}
	}
	if r := h.do("POST", "/v1/games", h.player, map[string]any{"category": cat, "rounds": 5}); r.Status != 409 {
		t.Errorf("a category with one live question served a game: %d", r.Status)
	}
}

// A question written for Kenya is asked only of a player who chose Kenya. A player who
// chose nothing, or whose choice is not a region at all, gets what is written for everyone
// and nothing else: a matatu question put to someone in Lagos is a bad question. This holds
// in every place the game picks one: a category's rounds, its count, and the tie-breakers,
// which are topped up from OTHER categories when this one is small and are the easiest
// place for one to leak. (What a player who DID choose a region is asked is tested in
// region_test.go.)
func TestRegionalQuestionsAreNeverAskedOfAPlayerWhoChoseNoRegion(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	other := h.category("Elsewhere")

	regional := map[string]bool{}
	for _, p := range []string{
		"Name something you smell at a Nairobi bus stage.",
		"Name something sold from a kiosk on a Kenyan roadside.",
		"Name a reason a matatu is late in the rain.",
		"Name something people argue about at a Kenyan wedding.",
	} {
		h.write(home, p, map[string]any{"region": "KE"})
		regional[p] = true
	}
	// Exactly six for everyone: five rounds, and one left over for a tie-breaker, so the
	// second tie-breaker has to come from another category.
	for _, p := range []string{
		"Name something people forget when they leave the house.",
		"Name something people do the moment they wake up.",
		"Name a reason someone might be late for work.",
		"Name something people lose inside their own house.",
		"Name something people do while waiting in a queue.",
		"Name something people keep in a kitchen drawer.",
	} {
		h.write(home, p, nil)
	}
	h.write(other, "Name something a person carries to a picnic.", nil)
	for _, p := range []string{
		"Name something served at a Nairobi nyama choma joint.",
		"Name a stage name a Kenyan matatu might have.",
		"Name something Kenyans say when it rains.",
	} {
		h.write(other, p, map[string]any{"region": "KE"})
		regional[p] = true
	}

	for _, c := range h.do("GET", "/v1/categories", "", nil).Body["categories"].([]any) {
		c := c.(map[string]any)
		if c["slug"] == home && c["questionCount"] != float64(6) {
			t.Errorf("a category counts %v questions for players, want only the 6 Global ones", c["questionCount"])
		}
	}

	for range 25 {
		spin := h.do("POST", "/v1/games", h.player, map[string]any{"category": home, "rounds": 5})
		if spin.Status != 201 {
			t.Fatalf("spin: %d %s", spin.Status, spin.Raw)
		}
		code := spin.Body["code"].(string)
		for _, r := range h.do("GET", "/v1/games/"+code, "", nil).Body["rounds"].([]any) {
			if p := r.(map[string]any)["prompt"].(string); regional[p] {
				t.Fatalf("a round asks %q, which is written for Kenya", p)
			}
		}

		game, _, err := h.st.GameByCode(context.Background(), code)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := h.st.GameConfig(context.Background(), game.ID)
		if err != nil {
			t.Fatal(err)
		}
		sudden, _ := cfg["sudden"].([]any)
		if len(sudden) != 2 {
			t.Fatalf("a game carries %d tie-breakers, want 2", len(sudden))
		}
		questions, err := h.st.QuestionsWithAnswers(context.Background(), []string{sudden[0].(string), sudden[1].(string)})
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range questions {
			if regional[q.Prompt] {
				t.Fatalf("a tie-breaker asks %q, which is written for Kenya", q.Prompt)
			}
		}
	}

	// A category with only regional questions has nothing to ask yet.
	kenyaOnly := h.category("Only Kenya")
	for _, p := range []string{
		"Name a Kenyan dish eaten on Sunday.",
		"Name a Kenyan football team players support.",
		"Name something you buy at a Kenyan market.",
		"Name a Kenyan radio station people listen to.",
		"Name a place people go on a Kenyan holiday.",
		"Name a Kenyan musician people dance to.",
	} {
		h.write(kenyaOnly, p, map[string]any{"region": "KE"})
	}
	if r := h.do("POST", "/v1/games", h.player, map[string]any{"category": kenyaOnly, "rounds": 5}); r.Status != 409 {
		t.Errorf("a category of only regional questions started a game: %d %s", r.Status, r.Raw)
	}
}

// ---------------------------------------------------------------- validation

func TestEveryProblemIsReportedAtOnce(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	r := h.ed("POST", "/v1/admin/questions", map[string]any{
		"category": food, "prompt": "Short", "region": "Kenya", "difficulty": "brutal", "status": "published",
		"answers": []any{ans("One", 70), ans("", 20), ans("One", 50)},
	})
	if r.Status != 422 || r.Body["error"] != "invalid" {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
	fields := map[string]bool{}
	for _, p := range r.Body["problems"].([]any) {
		fields[p.(map[string]any)["field"].(string)] = true
	}
	for _, want := range []string{"prompt", "region", "difficulty", "status", "answers[1].text", "answers[2].text", "answers"} {
		if !fields[want] {
			t.Errorf("no problem reported for %q; got %v", want, fields)
		}
	}
}

func TestAnUnknownCategoryAndUnknownFields(t *testing.T) {
	h := newHarness(t)
	if r := h.ed("POST", "/v1/admin/questions", question("nowhere", "Name something that has no category at all.", nil)); r.Status != 422 || r.Body["field"] != "category" {
		t.Errorf("unknown category: %d %s", r.Status, r.Raw)
	}
	food := h.category("Food")
	body := question(food, "Name something with a stray field on it.", nil)
	body["colour"] = "red"
	if r := h.ed("POST", "/v1/admin/questions", body); r.Status != 400 {
		t.Errorf("a typo in a field name should be refused, got %d", r.Status)
	}
	if r := h.ed("GET", "/v1/admin/questions/not-a-uuid", nil); r.Status != 404 {
		t.Errorf("a malformed id: %d, want 404", r.Status)
	}
	if r := h.ed("GET", "/v1/admin/questions/00000000-0000-0000-0000-000000000000", nil); r.Status != 404 {
		t.Errorf("a missing question: %d, want 404", r.Status)
	}
}

func TestDuplicateWordingSaysWhichQuestionIsInTheWay(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	prompt := "Name something people burn while cooking."
	id := h.write(food, prompt, nil)

	cases := []struct{ status, want string }{
		{"approved", "already live"},
		{"draft", "already a draft"},
		{"retired", "archived"},
	}
	for _, c := range cases {
		if c.status != "approved" {
			h.ed("POST", "/v1/admin/questions/bulk", map[string]any{"ids": []string{id}, "status": c.status})
		}
		r := h.ed("POST", "/v1/admin/questions", question(food, strings.ToUpper(prompt), nil))
		if r.Status != 409 || r.Body["error"] != "duplicate" || r.Body["existingId"] != id {
			t.Fatalf("%s: %d %s", c.status, r.Status, r.Raw)
		}
		if msg := r.Body["message"].(string); !strings.Contains(msg, c.want) {
			t.Errorf("%s: message %q does not say %q", c.status, msg, c.want)
		}
	}
}

func TestSavingOverSomeoneElsesChange(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	id := h.write(food, "Name something people do at a bus stop.", nil)

	mine := question(food, "Name something people do at a bus stop, my wording.", map[string]any{"revision": 1})
	theirs := question(food, "Name something people do at a bus stop, their wording.", map[string]any{"revision": 1})

	if r := h.ed("PUT", "/v1/admin/questions/"+id, theirs); r.Status != 200 || r.Body["revision"] != float64(2) {
		t.Fatalf("first save: %d %s", r.Status, r.Raw)
	}
	r := h.ed("PUT", "/v1/admin/questions/"+id, mine)
	if r.Status != 409 || r.Body["error"] != "stale" {
		t.Fatalf("second save: %d %s", r.Status, r.Raw)
	}
	if got := h.ed("GET", "/v1/admin/questions/"+id, nil).Body["prompt"]; got != "Name something people do at a bus stop, their wording." {
		t.Errorf("the first save was overwritten: %v", got)
	}

	delete(mine, "revision")
	if r := h.ed("PUT", "/v1/admin/questions/"+id, mine); r.Status != 422 || r.Body["field"] != "revision" {
		t.Errorf("a save that names no version: %d %s", r.Status, r.Raw)
	}
}

// ------------------------------------------------------------ list and tools

func TestListQueryParameters(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	music := h.category("Music")
	h.write(food, "Name something eaten with ugali.", map[string]any{"region": "ke"}) // case is forgiven
	h.write(music, "Name a song everybody knows by heart.", nil)
	h.write(music, "Name a band that split up too soon.", map[string]any{"status": "draft"})

	ids := func(path string) []string {
		t.Helper()
		r := h.ed("GET", path, nil)
		if r.Status != 200 {
			t.Fatalf("%s: %d %s", path, r.Status, r.Raw)
		}
		var out []string
		for _, it := range list(r) {
			out = append(out, it["prompt"].(string))
		}
		return out
	}
	if got := ids("/v1/admin/questions?region=KE"); len(got) != 1 || !strings.Contains(got[0], "ugali") {
		t.Errorf("region=KE: %v", got)
	}
	if got := ids("/v1/admin/questions?region=ke"); len(got) != 1 {
		t.Errorf("region=ke: %v", got)
	}
	if got := ids("/v1/admin/questions?category=" + music + "&status=approved"); len(got) != 1 {
		t.Errorf("music live: %v", got)
	}
	if got := ids("/v1/admin/questions?status=draft,approved&category=" + music); len(got) != 2 {
		t.Errorf("music draft+live: %v", got)
	}
	if got := ids("/v1/admin/questions?q=SONG"); len(got) != 1 {
		t.Errorf("search: %v", got)
	}
	if got := ids("/v1/admin/questions?sort=prompt"); got[0] != "Name a band that split up too soon." {
		t.Errorf("alphabetical: %v", got)
	}
	if got := ids("/v1/admin/questions?sort=prompt&order=desc"); got[0] != "Name something eaten with ugali." {
		t.Errorf("reverse alphabetical: %v", got)
	}
	if got := ids("/v1/admin/questions?limit=1&offset=1"); len(got) != 1 {
		t.Errorf("paging: %v", got)
	}

	r := h.ed("GET", "/v1/admin/questions?status=approved", nil)
	if r.Body["total"] != float64(2) {
		t.Errorf("total = %v", r.Body["total"])
	}
	counts := r.Body["counts"].(map[string]any)
	if counts["approved"] != float64(2) || counts["draft"] != float64(1) {
		t.Errorf("counts = %v", counts)
	}

	for _, bad := range []string{"status=published", "region=Kenya", "source=robot", "usage=often", "sort=colour"} {
		if r := h.ed("GET", "/v1/admin/questions?"+bad, nil); r.Status != 422 {
			t.Errorf("?%s: %d, want 422", bad, r.Status)
		}
	}
}

func TestSimilarAndRegions(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	id := h.write(food, "Name something people forget when they leave the house.", nil)
	h.write(food, "Name something eaten at a Nairobi wedding.", map[string]any{"region": "KE"})

	get := func(q string) []any {
		r := h.ed("GET", "/v1/admin/questions/similar?"+q, nil)
		if r.Status != 200 {
			t.Fatalf("%d %s", r.Status, r.Raw)
		}
		return r.Body["similar"].([]any)
	}
	got := get("prompt=" + strings.ReplaceAll("Name something people forget when they go out of the house.", " ", "+"))
	if len(got) != 1 || got[0].(map[string]any)["id"] != id {
		t.Fatalf("similar = %v", got)
	}
	if got := get("prompt=name+something+people+forget+when+they+go+out+of+the+house&exclude=" + id); len(got) != 0 {
		t.Errorf("a question was its own duplicate: %v", got)
	}
	if got := get("prompt=forget"); len(got) != 0 {
		t.Errorf("one word is not enough to compare: %v", got)
	}
	// A bad exclude is ignored, not an error: this is a hint while typing.
	if got := get("prompt=name+something+people+forget+when+they+go+out+of+the+house&exclude=nope"); len(got) != 1 {
		t.Errorf("a bad exclude: %v", got)
	}

	r := h.ed("GET", "/v1/admin/regions", nil)
	regions := r.Body["regions"].([]any)
	if len(regions) != 2 || regions[0].(map[string]any)["region"] != "global" || regions[1].(map[string]any)["region"] != "KE" {
		t.Errorf("regions = %v", regions)
	}
}

func TestBulkChanges(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	a := h.write(food, "Name something people stir in a pot.", map[string]any{"status": "draft"})
	b := h.write(food, "Name something people season with.", map[string]any{"status": "draft"})

	r := h.ed("POST", "/v1/admin/questions/bulk", map[string]any{"ids": []string{a, b}, "status": "approved", "region": "ng", "difficulty": "hard"})
	if r.Status != 200 || r.Body["updated"] != float64(2) {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
	q := h.ed("GET", "/v1/admin/questions/"+a, nil).Body
	if q["status"] != "approved" || q["region"] != "NG" || q["difficulty"] != "hard" {
		t.Errorf("after: %v", q)
	}

	for name, body := range map[string]map[string]any{
		"no ids":         {"ids": []string{}, "status": "approved"},
		"bad id":         {"ids": []string{"nope"}, "status": "approved"},
		"nothing to do":  {"ids": []string{a}},
		"bad status":     {"ids": []string{a}, "status": "live"},
		"bad region":     {"ids": []string{a}, "region": "Nigeria"},
		"bad difficulty": {"ids": []string{a}, "difficulty": "extreme"},
		"bad category":   {"ids": []string{a}, "category": "nowhere"},
	} {
		if r := h.ed("POST", "/v1/admin/questions/bulk", body); r.Status != 422 {
			t.Errorf("%s: %d %s, want 422", name, r.Status, r.Raw)
		}
	}
	tooMany := make([]string, 201)
	for i := range tooMany {
		tooMany[i] = a
	}
	if r := h.ed("POST", "/v1/admin/questions/bulk", map[string]any{"ids": tooMany, "status": "retired"}); r.Status != 422 {
		t.Errorf("201 ids: %d", r.Status)
	}
}

// ---------------------------------------------------------------- categories

func TestManagingCategories(t *testing.T) {
	h := newHarness(t)
	r := h.ed("POST", "/v1/admin/categories", map[string]any{"name": "  Music &   Dance ", "tagline": "Songs", "accent": "#FF4FA3"})
	if r.Status != 201 || r.Body["slug"] != "music-dance" || r.Body["name"] != "Music & Dance" || r.Body["accent"] != "#ff4fa3" {
		t.Fatalf("create: %d %s", r.Status, r.Raw)
	}
	if r := h.ed("POST", "/v1/admin/categories", map[string]any{"name": "Plain"}); r.Status != 201 || r.Body["accent"] != "#9b7bff" {
		t.Errorf("a category with no colour gets the house one: %d %s", r.Status, r.Raw)
	}

	for name, body := range map[string]map[string]any{
		"no name":      {"tagline": "x"},
		"short name":   {"name": "x"},
		"long name":    {"name": strings.Repeat("n", 41)},
		"long tagline": {"name": "Fine", "tagline": strings.Repeat("t", 81)},
		"bad colour":   {"name": "Fine", "accent": "red"},
	} {
		if r := h.ed("POST", "/v1/admin/categories", body); r.Status != 422 {
			t.Errorf("%s: %d %s, want 422", name, r.Status, r.Raw)
		}
	}

	// Rename and hide.
	slug := "music-dance"
	if r := h.ed("PATCH", "/v1/admin/categories/"+slug, map[string]any{"name": "Dance", "active": false}); r.Status != 200 || r.Body["name"] != "Dance" || r.Body["active"] != false || r.Body["slug"] != slug {
		t.Fatalf("patch: %d %s", r.Status, r.Raw)
	}
	for _, c := range h.do("GET", "/v1/categories", "", nil).Body["categories"].([]any) {
		if c.(map[string]any)["slug"] == slug {
			t.Error("a hidden category is offered to players")
		}
	}
	if r := h.ed("PATCH", "/v1/admin/categories/nowhere", map[string]any{"name": "Nope"}); r.Status != 404 {
		t.Errorf("patching a missing category: %d", r.Status)
	}

	// Order must name every category.
	if r := h.ed("PUT", "/v1/admin/categories/order", map[string]any{"slugs": []string{slug}}); r.Status != 422 {
		t.Errorf("an incomplete order: %d", r.Status)
	}
	r = h.ed("PUT", "/v1/admin/categories/order", map[string]any{"slugs": []string{"plain", slug}})
	if r.Status != 200 {
		t.Fatalf("order: %d %s", r.Status, r.Raw)
	}
	cats := r.Body["categories"].([]any)
	if cats[0].(map[string]any)["slug"] != "plain" || cats[1].(map[string]any)["slug"] != slug {
		t.Errorf("order = %v", cats)
	}
}

func TestOverviewEndpoint(t *testing.T) {
	h := newHarness(t)
	food := h.category("Food")
	h.write(food, "Name something people burn while cooking.", nil)
	h.write(food, "Name something eaten with ugali.", map[string]any{"region": "KE"})
	h.write(food, "Name something still being written.", map[string]any{"status": "draft"})

	r := h.ed("GET", "/v1/admin/overview", nil)
	if r.Status != 200 {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
	tot := r.Body["totals"].(map[string]any)
	if tot["live"] != float64(2) || tot["fresh"] != float64(2) || tot["drafts"] != float64(1) {
		t.Errorf("totals = %v", tot)
	}
	if r.Body["windowDays"] != float64(14) || len(r.Body["activity"].([]any)) != 28 {
		t.Errorf("window = %v, days = %d", r.Body["windowDays"], len(r.Body["activity"].([]any)))
	}
	cats := r.Body["categories"].([]any)
	regions := cats[0].(map[string]any)["regions"].(map[string]any)
	if regions["global"] != float64(1) || regions["KE"] != float64(1) {
		t.Errorf("regions = %v", regions)
	}
}

// ------------------------------------------------------------------ password

func TestChangingAPassword(t *testing.T) {
	h := newHarness(t)

	login := h.do("POST", "/v1/auth/login", "", map[string]any{"email": editorEmail, "password": editorPassword})
	oldRefresh := login.Body["refreshToken"].(string)
	token := login.Body["accessToken"].(string)

	change := func(current, next string) reply {
		return h.do("POST", "/v1/me/password", token, map[string]any{"current": current, "next": next})
	}

	// A wrong current password is a 422 about that field. It must not be a 401, which
	// the browser takes to mean the session ended.
	if r := change("not it", "a brand new passphrase"); r.Status != 422 || r.Body["field"] != "current" {
		t.Errorf("wrong current password: %d %s", r.Status, r.Raw)
	}
	if r := change(editorPassword, "short"); r.Status != 422 || r.Body["field"] != "next" {
		t.Errorf("a short new password: %d %s", r.Status, r.Raw)
	}
	if r := change(editorPassword, editorPassword); r.Status != 422 || r.Body["field"] != "next" {
		t.Errorf("the same password again: %d %s", r.Status, r.Raw)
	}
	if r := h.do("POST", "/v1/auth/login", "", map[string]any{"email": editorEmail, "password": editorPassword}); r.Status != 200 {
		t.Fatalf("failed attempts must change nothing: %d", r.Status)
	}

	r := change(editorPassword, "a brand new passphrase")
	if r.Status != 200 || r.Body["accessToken"] == nil || r.Body["refreshToken"] == nil {
		t.Fatalf("change: %d %s", r.Status, r.Raw)
	}
	// This device is signed straight back in on the new session.
	if r2 := h.do("GET", "/v1/admin/overview", r.Body["accessToken"].(string), nil); r2.Status != 200 {
		t.Errorf("the new session: %d", r2.Status)
	}
	// Every other session is over.
	if r2 := h.do("POST", "/v1/auth/refresh", "", map[string]any{"refreshToken": oldRefresh}); r2.Status != 401 {
		t.Errorf("an old session survived the change: %d", r2.Status)
	}
	if r2 := h.do("POST", "/v1/auth/login", "", map[string]any{"email": editorEmail, "password": editorPassword}); r2.Status != 401 {
		t.Errorf("the old password still works: %d", r2.Status)
	}
	if r2 := h.do("POST", "/v1/auth/login", "", map[string]any{"email": editorEmail, "password": "a brand new passphrase"}); r2.Status != 200 {
		t.Errorf("the new password does not work: %d", r2.Status)
	}

	// A guest has no password to change.
	if r := h.do("POST", "/v1/me/password", h.player, map[string]any{"current": "x", "next": "a long enough password"}); r.Status != 403 {
		t.Errorf("a guest changing a password: %d, want 403", r.Status)
	}
	if r := h.do("POST", "/v1/me/password", "", map[string]any{"current": "x", "next": "y"}); r.Status != 401 {
		t.Errorf("signed out: %d, want 401", r.Status)
	}
}
