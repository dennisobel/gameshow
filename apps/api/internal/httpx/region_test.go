package httpx_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennisobel/gameshow/apps/api/internal/spin"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// These cover what a player is asked: the region they chose, the mix of local and
// everyone's questions, and steering away from what they have played. They drive the real
// router and a real Postgres (see package testdb) and skip without one.

var everyoneWordings = []string{
	"Name something people keep in a kitchen drawer.",
	"Name something people forget when they leave the house.",
	"Name something people do the moment they wake up.",
	"Name a reason someone might be late for work.",
	"Name something people lose inside their own house.",
	"Name something people do while waiting in a queue.",
	"Name something you carry in a bag every day.",
	"Name something people buy at a market on a Saturday.",
	"Name something people complain about on a long journey.",
	"Name something people say when they answer the phone.",
}

var kenyaWordings = []string{
	"Name something you smell at a Nairobi bus stage.",
	"Name something sold from a kiosk on a Kenyan roadside.",
	"Name a reason a matatu is late in the rain.",
	"Name something people argue about at a Kenyan wedding.",
	"Name something served at a Nairobi nyama choma joint.",
	"Name a stage name a Kenyan matatu might have.",
	"Name something Kenyans say when it rains.",
	"Name a Kenyan dish eaten on Sunday.",
	"Name a Kenyan football team players support.",
	"Name something you buy at a Kenyan market.",
}

// fill writes approved questions, for everyone or for a region, and returns their ids in
// the order given.
func (h *harness) fill(category string, prompts []string, region string) []string {
	h.t.Helper()
	var extra map[string]any
	if region != "" {
		extra = map[string]any{"region": region}
	}
	ids := make([]string, len(prompts))
	for i, p := range prompts {
		ids[i] = h.write(category, p, extra)
	}
	return ids
}

// spin starts a game as this player and returns its share code.
func (h *harness) spin(token string, body map[string]any) string {
	h.t.Helper()
	r := h.do("POST", "/v1/games", token, body)
	if r.Status != 201 {
		h.t.Fatalf("spin %v: %d %s", body, r.Status, r.Raw)
	}
	return r.Body["code"].(string)
}

// prompts are the questions of a stored game.
func (h *harness) prompts(code string) []string {
	h.t.Helper()
	r := h.do("GET", "/v1/games/"+code, "", nil)
	if r.Status != 200 {
		h.t.Fatalf("game %s: %d %s", code, r.Status, r.Raw)
	}
	var out []string
	for _, round := range r.Body["rounds"].([]any) {
		out = append(out, round.(map[string]any)["prompt"].(string))
	}
	return out
}

// tieBreakers are the questions a game keeps back in case it ends level.
func (h *harness) tieBreakers(code string) []string {
	h.t.Helper()
	ctx := context.Background()
	game, _, err := h.st.GameByCode(ctx, code)
	if err != nil {
		h.t.Fatal(err)
	}
	cfg, err := h.st.GameConfig(ctx, game.ID)
	if err != nil {
		h.t.Fatal(err)
	}
	var ids []string
	sudden, _ := cfg["sudden"].([]any)
	for _, v := range sudden {
		ids = append(ids, v.(string))
	}
	qs, err := h.st.QuestionsWithAnswers(ctx, ids)
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for _, q := range qs {
		out = append(out, q.Prompt)
	}
	return out
}

// played records that this user played the question, against the computer, as the live
// server does when a round closes.
func (h *harness) played(userID, categorySlug, questionID string) {
	h.t.Helper()
	ctx := context.Background()
	cat, err := h.st.CategoryBySlug(ctx, categorySlug)
	if err != nil {
		h.t.Fatal(err)
	}
	game, err := h.st.CreateGame(ctx, store.NewGame{
		ShareCode: spin.NewShareCode(6), CategoryID: cat.ID, Rounds: 1, Seed: 1,
		QuestionIDs: []string{questionID}, Config: map[string]any{},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	m, err := h.st.CreateMatch(ctx, store.NewMatch{
		GameID: game.ID, HostID: &userID, P1User: &userID,
		P1Name: "P1", P2Name: "Computer", P2IsBot: true, Mode: "bot",
	})
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.st.CloseRound(ctx, store.RoundResult{MatchID: m.ID, RoundNo: 1, QuestionID: questionID, Points: 10}); err != nil {
		h.t.Fatal(err)
	}
}

// guest signs in another player, who has played nothing.
func (h *harness) guest(name string) (token, id string) {
	h.t.Helper()
	r := h.do("POST", "/v1/auth/guest", "", map[string]any{"displayName": name})
	if r.Status != 201 {
		h.t.Fatalf("guest: %d %s", r.Status, r.Raw)
	}
	return r.Body["accessToken"].(string), r.Body["user"].(map[string]any)["id"].(string)
}

// within counts how many of these prompts are among those.
func within(prompts, among []string) int {
	n := 0
	for _, p := range prompts {
		if slices.Contains(among, p) {
			n++
		}
	}
	return n
}

func sameSet(a, b []string) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))
	return slices.Equal(a, b)
}

// ------------------------------------------------------------------- the mix

func TestAPlayerWhoChoseARegionIsAskedMostlyThatRegion(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	h.fill(home, everyoneWordings[:6], "")
	h.fill(home, kenyaWordings[:6], "KE")

	for range 20 {
		code := h.spin(h.player, map[string]any{"category": home, "rounds": 5, "region": "KE"})
		got := h.prompts(code)
		if len(got) != 5 || len(slices.Compact(slices.Sorted(slices.Values(got)))) != 5 {
			t.Fatalf("a game has %d questions, or repeats one: %q", len(got), got)
		}
		// Three of five: more than half, and the rest are for everyone.
		if n := within(got, kenyaWordings); n != 3 {
			t.Fatalf("a Kenyan player's game asks %d Kenyan questions, want 3 of 5: %q", n, got)
		}
		// The tie-breakers follow the same rule, and are never a question already asked.
		tie := h.tieBreakers(code)
		if len(tie) != 2 || within(tie, got) != 0 || within(tie, kenyaWordings) != 1 {
			t.Fatalf("tie-breakers %q beside %q: want two new ones, one of them Kenyan", tie, got)
		}
	}

	// A lower-case code is a region too: it is what a hand-typed link might carry.
	code := h.spin(h.player, map[string]any{"category": home, "rounds": 5, "region": "ke"})
	if n := within(h.prompts(code), kenyaWordings); n != 3 {
		t.Errorf("region \"ke\" asked %d Kenyan questions, want 3", n)
	}
}

// What is not a region, or is a region nobody has written for, must not stop a game or
// quietly serve one the player did not choose.
func TestAnythingThatIsNotARegionIsAGameOfEveryonesQuestions(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	h.fill(home, everyoneWordings[:6], "")
	h.fill(home, kenyaWordings[:6], "KE")

	for _, region := range []string{"", "global", "GLOBAL", "kenya", "K3", "K", " ", "KE; DROP TABLE questions", "NG"} {
		code := h.spin(h.player, map[string]any{"category": home, "rounds": 5, "region": region})
		if n := within(h.prompts(code), kenyaWordings); n != 0 {
			t.Errorf("region %q asked %d Kenyan questions, want none", region, n)
		}
		if n := within(h.tieBreakers(code), kenyaWordings); n != 0 {
			t.Errorf("region %q has %d Kenyan tie-breakers, want none", region, n)
		}
	}
}

func TestAFewLocalQuestionsAreAllUsedAndEveryonesFillTheRest(t *testing.T) {
	h := newHarness(t)

	// One Kenyan question is fewer than the three the mix wants: it is used, every time.
	few := h.category("Few")
	h.fill(few, everyoneWordings[:8], "")
	h.fill(few, kenyaWordings[:1], "KE")
	for range 10 {
		got := h.prompts(h.spin(h.player, map[string]any{"category": few, "rounds": 5, "region": "KE"}))
		if n := within(got, kenyaWordings); n != 1 {
			t.Fatalf("asked %d Kenyan questions, want the 1 there is: %q", n, got)
		}
	}

	// When everyone's questions run short, the region's make up the difference.
	mostly := h.category("Mostly Kenya")
	h.fill(mostly, everyoneWordings[:1], "")
	h.fill(mostly, kenyaWordings[:6], "KE")
	got := h.prompts(h.spin(h.player, map[string]any{"category": mostly, "rounds": 5, "region": "KE"}))
	if n := within(got, kenyaWordings); n != 4 || within(got, everyoneWordings) != 1 {
		t.Errorf("a category with one question for everyone asked %d Kenyan questions, want 4 and that one: %q", n, got)
	}
	// ...which is only so for a player who chose it. For anyone else it is too small a bank.
	if r := h.do("POST", "/v1/games", h.player, map[string]any{"category": mostly, "rounds": 5}); r.Status != 409 {
		t.Errorf("a category with one question for everyone served a game with no region chosen: %d %s", r.Status, r.Raw)
	}

	// Too few of both together is too small a bank, as it always was.
	small := h.category("Small")
	h.fill(small, everyoneWordings[:3], "")
	h.fill(small, kenyaWordings[:1], "KE")
	if r := h.do("POST", "/v1/games", h.player, map[string]any{"category": small, "rounds": 5, "region": "KE"}); r.Status != 409 {
		t.Errorf("four questions served a game of five: %d %s", r.Status, r.Raw)
	}
}

// A game is said to be from a region only if it was dealt some of that region's questions.
// A player can ask for Kenya in a category that has nothing written for Kenya yet; what they
// get is everyone's questions, and a lobby that said "Kenya" over them would be wrong.
func TestAGameIsOnlyFromARegionIfItWasDealtItsQuestions(t *testing.T) {
	h := newHarness(t)
	plain := h.category("Plain") // nothing written for Kenya
	mixed := h.category("Mixed") // one question for Kenya
	elsewhere := h.category("Elsewhere")
	h.fill(plain, everyoneWordings[:6], "")
	h.fill(mixed, everyoneWordings[:6], "")
	h.fill(mixed, kenyaWordings[:1], "KE")
	// Kenyan questions exist elsewhere in the bank, where a tie-breaker top-up could reach.
	h.fill(elsewhere, kenyaWordings[1:7], "KE")
	h.fill(elsewhere, everyoneWordings[6:9], "")

	region := func(code string) any { return h.do("GET", "/v1/games/"+code, "", nil).Body["region"] }

	for range 20 {
		code := h.spin(h.player, map[string]any{"category": plain, "rounds": 5, "region": "KE"})
		if got := region(code); got != "" {
			t.Fatalf("a game with no Kenyan question says it is from %v, want it to say nothing", got)
		}
		if n := within(h.prompts(code), kenyaWordings) + within(h.tieBreakers(code), kenyaWordings); n != 0 {
			t.Fatalf("a game recorded as everyone's holds %d Kenyan questions, in its rounds or its tie-breakers", n)
		}
	}

	// One Kenyan question is enough to say so: it is in the game.
	code := h.spin(h.player, map[string]any{"category": mixed, "rounds": 5, "region": "KE"})
	if got := region(code); got != "KE" || within(h.prompts(code), kenyaWordings) != 1 {
		t.Errorf("a game dealt 1 Kenyan question says it is from %v (%q)", got, h.prompts(code))
	}

	// A room agrees with its board, and so does a room opened from a link to it.
	open := func(body map[string]any) any {
		t.Helper()
		body["name"], body["bot"] = "Host", true
		r := h.do("POST", "/v1/rooms", h.player, body)
		if r.Status != 201 {
			t.Fatalf("open a room %v: %d %s", body, r.Status, r.Raw)
		}
		return h.do("GET", "/v1/rooms/"+r.Body["code"].(string), "", nil).Body["region"]
	}
	if got := open(map[string]any{"category": plain, "region": "KE"}); got != "" {
		t.Errorf("a room dealt everyone's questions says its region is %v", got)
	}
	if got := open(map[string]any{"category": mixed, "region": "KE"}); got != "KE" {
		t.Errorf("a room dealt a Kenyan question says its region is %v, want KE", got)
	}
	plainCode := h.spin(h.player, map[string]any{"category": plain, "rounds": 5, "region": "KE"})
	if got := open(map[string]any{"gameCode": plainCode, "region": "KE"}); got != "" {
		t.Errorf("a room opened from a board of everyone's questions says its region is %v", got)
	}
}

// ------------------------------------------------------- what the app shows

func TestTheRegionsOnOfferAndWhatEachCategoryHas(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	h.fill(home, everyoneWordings[:6], "")

	regions := func() []any {
		t.Helper()
		r := h.do("GET", "/v1/regions", "", nil) // no sign-in: it is read before the player does anything
		if r.Status != 200 {
			t.Fatalf("regions: %d %s", r.Status, r.Raw)
		}
		list, ok := r.Body["regions"].([]any)
		if !ok {
			t.Fatalf("regions is %s, want a list, even an empty one", r.Raw)
		}
		return list
	}
	if got := regions(); len(got) != 0 {
		t.Fatalf("with nothing written for any region, the game offers %v", got)
	}

	// Short of a game's worth, a region is kept back; a draft does not make up the number.
	h.fill(home, kenyaWordings[:4], "KE")
	h.write(home, kenyaWordings[4], map[string]any{"region": "KE", "status": "draft"})
	if got := regions(); len(got) != 0 {
		t.Fatalf("four live questions is offered: %v", got)
	}
	h.write(home, kenyaWordings[5], map[string]any{"region": "KE"})
	got := regions()
	if len(got) != 1 || got[0].(map[string]any)["code"] != "KE" || got[0].(map[string]any)["questions"] != float64(5) {
		t.Fatalf("regions = %v, want Kenya with 5", got)
	}

	// A category's count is what this player could be asked.
	count := func(query string) float64 {
		t.Helper()
		for _, c := range h.do("GET", "/v1/categories"+query, "", nil).Body["categories"].([]any) {
			if c := c.(map[string]any); c["slug"] == home {
				return c["questionCount"].(float64)
			}
		}
		t.Fatalf("category %q is not listed", home)
		return 0
	}
	for query, want := range map[string]float64{
		"": 6, "?region=KE": 11, "?region=ke": 11, "?region=NG": 6, "?region=global": 6, "?region=nonsense": 6,
	} {
		if got := count(query); got != want {
			t.Errorf("GET /v1/categories%s counts %v, want %v", query, got, want)
		}
	}
}

// ------------------------------------------------------------ no repeats

func TestWhatAPlayerHasAlreadyPlayedIsAskedLast(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	ids := h.fill(home, everyoneWordings[:8], "")

	// This player has played three of the eight. Five rounds: the five they have not.
	for _, id := range ids[:3] {
		h.played(h.playerID, home, id)
	}
	for range 15 {
		got := h.prompts(h.spin(h.player, map[string]any{"category": home, "rounds": 5}))
		if !sameSet(got, everyoneWordings[3:8]) {
			t.Fatalf("a player who has played 3 of 8 is asked %q, want exactly the 5 they have not", got)
		}
	}

	// That is this player's history, and nobody else's: another player still draws from all.
	other, _ := h.guest("Other")
	seen := map[string]bool{}
	for range 40 {
		for _, p := range h.prompts(h.spin(other, map[string]any{"category": home, "rounds": 5})) {
			seen[p] = true
		}
	}
	for _, p := range everyoneWordings[:3] {
		if !seen[p] {
			t.Errorf("another player never saw %q in 40 games: someone else's history is leaking into theirs", p)
		}
	}

	// Once a player has played the lot, what they played longest ago comes first.
	for _, id := range ids[3:] {
		h.played(h.playerID, home, id)
	}
	for range 5 {
		got := h.prompts(h.spin(h.player, map[string]any{"category": home, "rounds": 5}))
		if !sameSet(got, everyoneWordings[:5]) {
			t.Fatalf("after playing all eight, the player is asked %q, want the five played longest ago", got)
		}
	}
	// ...and playing one again sends it to the back of the line.
	h.played(h.playerID, home, ids[0])
	got := h.prompts(h.spin(h.player, map[string]any{"category": home, "rounds": 5}))
	if !sameSet(got, everyoneWordings[1:6]) {
		t.Errorf("after replaying the first question, the player is asked %q, want the next five in line", got)
	}
}

// Freshness works inside the mix, not against it: a Kenyan player who has played every
// Kenyan question still gets three of them, the ones played longest ago.
func TestFreshnessWorksWithinTheRegionalMix(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	h.fill(home, everyoneWordings[:6], "")
	kenya := h.fill(home, kenyaWordings[:6], "KE")

	// Played, oldest first: kenya[0] longest ago, kenya[5] most recently.
	for _, id := range kenya {
		h.played(h.playerID, home, id)
	}
	for range 5 {
		got := h.prompts(h.spin(h.player, map[string]any{"category": home, "rounds": 5, "region": "KE"}))
		if n := within(got, kenyaWordings); n != 3 || within(got, kenyaWordings[:3]) != 3 {
			t.Fatalf("asked %q: want 3 Kenyan questions, the three played longest ago", got)
		}
		if within(got, everyoneWordings) != 2 {
			t.Fatalf("asked %q: want the other two from everyone's", got)
		}
	}
}

// ---------------------------------------------------- shared links and rooms

func TestAShareCodeKeepsItsBoardAndItsRegion(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	h.fill(home, everyoneWordings[:6], "")
	h.fill(home, kenyaWordings[:6], "KE")

	code := h.spin(h.player, map[string]any{"category": home, "rounds": 5, "region": "KE"})
	first := h.prompts(code)

	// A link says where its questions are from, so nobody is handed a board blind.
	if got := h.do("GET", "/v1/games/"+code, "", nil).Body["region"]; got != "KE" {
		t.Errorf("a Kenyan board's link says its region is %v, want KE", got)
	}
	everyones := h.spin(h.player, map[string]any{"category": home, "rounds": 5})
	if got := h.do("GET", "/v1/games/"+everyones, "", nil).Body["region"]; got != "" {
		t.Errorf("a board of everyone's questions says its region is %v, want none", got)
	}

	// The board is fixed when it is spun. Playing it (or anything else) afterwards, which
	// changes what the host would be dealt next, does not change what the link shows.
	game, _, err := h.st.GameByCode(context.Background(), code)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range game.QuestionIDs {
		h.played(h.playerID, home, id)
	}
	if again := h.prompts(code); !slices.Equal(first, again) {
		t.Errorf("a shared board changed after it was played:\n before %q\n after  %q", first, again)
	}

	// A friend who opens a room from the link plays that board, from its region, whatever
	// they ask for: the host's choice is the game's.
	friend, _ := h.guest("Friend")
	for _, asked := range []string{"", "NG"} {
		r := h.do("POST", "/v1/rooms", friend, map[string]any{"gameCode": code, "name": "Wanjiru", "region": asked, "bot": true})
		if r.Status != 201 {
			t.Fatalf("room from a share code (asking for %q): %d %s", asked, r.Status, r.Raw)
		}
		peek := h.do("GET", "/v1/rooms/"+r.Body["code"].(string), "", nil)
		if peek.Body["region"] != "KE" {
			t.Errorf("a room opened from a Kenyan board and asking for %q says its questions are from %v, want KE", asked, peek.Body["region"])
		}
	}
}

func TestARoomIsDealtForTheRegionItsHostChose(t *testing.T) {
	h := newHarness(t)
	home := h.category("Home")
	h.fill(home, everyoneWordings[:6], "")
	h.fill(home, kenyaWordings[:6], "KE")

	open := func(token, region string) map[string]any {
		t.Helper()
		body := map[string]any{"category": home, "name": "Host", "rounds": 5, "region": region}
		r := h.do("POST", "/v1/rooms", token, body)
		if r.Status != 201 {
			t.Fatalf("open a room for %q: %d %s", region, r.Status, r.Raw)
		}
		peek := h.do("GET", "/v1/rooms/"+r.Body["code"].(string), "", nil)
		if peek.Status != 200 {
			t.Fatalf("peek: %d %s", peek.Status, peek.Raw)
		}
		return peek.Body
	}

	// A friend with the code sees where the questions are from before they join.
	room := open(h.player, "KE")
	if room["region"] != "KE" {
		t.Errorf("a room opened for Kenya says %v", room["region"])
	}
	friend, _ := h.guest("Friend")
	if r := h.do("POST", "/v1/rooms/"+room["code"].(string)+"/join", friend, map[string]any{"name": "Friend"}); r.Status != 200 {
		t.Fatalf("join: %d %s", r.Status, r.Raw)
	}
	if again := h.do("GET", "/v1/rooms/"+room["code"].(string), "", nil); again.Body["region"] != "KE" {
		t.Errorf("after a friend joined, the room says %v", again.Body["region"])
	}

	// A room for everyone names no region. So does one whose choice was not a region.
	for _, region := range []string{"", "kenya", "global"} {
		host, _ := h.guest("Host " + region)
		if got := open(host, region)["region"]; got != "" {
			t.Errorf("a room opened with region %q says %v, want none", region, got)
		}
	}
}
