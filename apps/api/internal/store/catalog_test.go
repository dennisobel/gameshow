package store_test

import (
	"slices"
	"testing"

	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// These cover what the game may ask a player: the questions it counts, draws from and
// offers. They need a real Postgres (see package testdb) and skip without one.

// wordings are distinct, ordinary questions, so a test can write as many as it needs
// without meeting the rule against the same question twice in a category.
var wordings = []string{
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
	"Name something a person fixes with a spare screwdriver.",
	"Name something people hang on a wall at home.",
}

func poolOf(t *testing.T, e *env, categoryID, region string) map[string]store.PoolQuestion {
	t.Helper()
	pool, err := e.st.PlayableQuestions(bg, categoryID, region)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.PoolQuestion{}
	for _, q := range pool {
		out[q.ID] = q
	}
	return out
}

func TestPlayableQuestionsAreTheApprovedOnesForThePlayersRegion(t *testing.T) {
	e := newEnv(t)
	cat, err := e.st.CategoryBySlug(bg, e.food)
	if err != nil {
		t.Fatal(err)
	}

	everyone := e.write(t, wordings[0])
	kenya := e.write(t, wordings[1], inRegion("KE"))
	nigeria := e.write(t, wordings[2], inRegion("NG"))
	// None of these is asked of anyone: only an approved question is ever played.
	e.write(t, wordings[3], inRegion("KE"), withStatus("draft"))
	e.write(t, wordings[4], inRegion("KE"), withStatus("review"))
	e.write(t, wordings[5], inRegion("KE"), withStatus("retired"))
	e.write(t, wordings[6], withStatus("retired"))

	// A player who chose no region is asked only what is written for everyone.
	for _, region := range []string{"", "global"} {
		got := poolOf(t, e, cat.ID, region)
		if len(got) != 1 || got[everyone].ID == "" || got[everyone].Local {
			t.Errorf("region %q: pool = %+v, want only the question for everyone, not marked local", region, got)
		}
	}

	// A player who chose Kenya is asked those and Kenya's, and Kenya's are marked so the
	// mix can tell them apart.
	got := poolOf(t, e, cat.ID, "KE")
	if len(got) != 2 {
		t.Fatalf("Kenya's pool has %d questions, want 2: %+v", len(got), got)
	}
	if q := got[everyone]; q.ID == "" || q.Local {
		t.Errorf("a question for everyone is %+v, want it present and not local", q)
	}
	if q := got[kenya]; q.ID == "" || !q.Local || q.Difficulty != "easy" {
		t.Errorf("a question for Kenya is %+v, want it present, local, and carrying its difficulty", q)
	}
	if _, ok := got[nigeria]; ok {
		t.Error("a player who chose Kenya is asked a question written for Nigeria")
	}

	// A region nobody has written for is the same as none: the player is not left empty-handed.
	if got := poolOf(t, e, cat.ID, "TZ"); len(got) != 1 {
		t.Errorf("a region with no questions of its own leaves %d to ask, want the 1 for everyone", len(got))
	}
}

func TestCategoriesCountWhatThePlayerCouldBeAsked(t *testing.T) {
	e := newEnv(t)
	e.write(t, wordings[0])
	e.write(t, wordings[1])
	e.write(t, wordings[2], inRegion("KE"))
	e.write(t, wordings[3], inRegion("NG"))
	e.write(t, wordings[4], inRegion("KE"), withStatus("draft"))

	count := func(region string) int {
		t.Helper()
		cats, err := e.st.Categories(bg, region)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cats {
			if c.Slug == e.food {
				return c.QuestionCount
			}
		}
		t.Fatalf("category %q is not listed", e.food)
		return 0
	}
	// The count is what the player could be asked, so a card never promises a game the
	// player cannot have.
	for region, want := range map[string]int{"": 2, "global": 2, "KE": 3, "NG": 3, "TZ": 2} {
		if got := count(region); got != want {
			t.Errorf("category count for region %q = %d, want %d", region, got, want)
		}
	}
}

func TestARegionIsOfferedOnceItHasAGamesWorthOfLiveQuestions(t *testing.T) {
	e := newEnv(t)
	offered := func() map[string]int {
		t.Helper()
		list, err := e.st.OfferedRegions(bg)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, r := range list {
			out[r.Code] = r.Questions
		}
		return out
	}
	if got := offered(); len(got) != 0 {
		t.Fatalf("an empty bank offers %v", got)
	}

	// One short of a game's worth: not yet. A draft and a retired question are not live,
	// so they do not make up the difference.
	for _, p := range wordings[:store.MinOfferedQuestions-1] {
		e.write(t, p, inRegion("KE"))
	}
	e.write(t, wordings[5], inRegion("KE"), withStatus("draft"))
	e.write(t, wordings[6], inRegion("KE"), withStatus("retired"))
	if got := offered(); len(got) != 0 {
		t.Fatalf("a region with %d live questions is offered: %v", store.MinOfferedQuestions-1, got)
	}

	e.write(t, wordings[7], inRegion("KE"))
	if got := offered(); got["KE"] != store.MinOfferedQuestions || len(got) != 1 {
		t.Fatalf("offered = %v, want Kenya with %d", got, store.MinOfferedQuestions)
	}

	// Questions spread over categories add up, and the most written-for region comes first.
	home, err := e.st.CreateCategory(bg, "Home", "", "#33aaff")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range wordings[:store.MinOfferedQuestions+1] {
		e.write(t, p, inRegion("NG"), inCategory(home.Slug))
	}
	list, err := e.st.OfferedRegions(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Code != "NG" || list[0].Questions != 6 || list[1].Code != "KE" {
		t.Errorf("offered = %+v, want Nigeria (6) before Kenya (5)", list)
	}

	// Everyone is not a region a player can pick, however many questions are written for it.
	// (Wording is unique within a category whatever its region, so these are different.)
	for _, p := range wordings[store.MinOfferedQuestions+1 : 2*store.MinOfferedQuestions+1] {
		e.write(t, p, inCategory(home.Slug))
	}
	if got := offered(); len(got) != 2 || got["global"] != 0 {
		t.Errorf("offered = %v, want only Nigeria and Kenya", got)
	}

	// A hidden category is not played, so its questions do not make a region worth offering.
	off := false
	if err := e.st.UpdateCategory(bg, home.Slug, store.CategoryUpdate{Active: &off}); err != nil {
		t.Fatal(err)
	}
	if got := offered(); len(got) != 1 || got["KE"] == 0 {
		t.Errorf("offered = %v after hiding Nigeria's only category, want only Kenya", got)
	}
}

func TestLastPlayedIsWhatThatPlayerPlayedAndNobodyElse(t *testing.T) {
	e := newEnv(t)
	friend, err := e.st.CreateGuest(bg, "Friend", 0)
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := e.st.CreateGuest(bg, "Stranger", 0)
	if err != nil {
		t.Fatal(err)
	}
	q1 := e.write(t, wordings[0])
	q2 := e.write(t, wordings[1])
	q3 := e.write(t, wordings[2])
	all := []string{q1, q2, q3}

	// The host plays q1 against the computer, and q2 against a friend. The friend sat on
	// the other side of q2 and has played it too.
	e.play(t, q1, e.food, e.user, nil, nil)
	e.play(t, q2, e.food, e.user, &friend.ID, nil)

	last := func(user string, ids ...string) map[string]string {
		t.Helper()
		got, err := e.st.LastPlayed(bg, user, ids)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for id, at := range got {
			if at.IsZero() {
				t.Errorf("question %s has no time", id)
			}
			out[id] = at.String()
		}
		return out
	}
	if got := last(e.user, all...); len(got) != 2 || got[q1] == "" || got[q2] == "" {
		t.Errorf("host has played %v, want q1 and q2", got)
	}
	if got := last(friend.ID, all...); len(got) != 1 || got[q2] == "" {
		t.Errorf("the friend has played %v, want only q2", got)
	}
	if got := last(stranger.ID, all...); len(got) != 0 {
		t.Errorf("a player who has played nothing has played %v", got)
	}

	// Only what is asked about is answered, and nothing is asked about for nobody.
	if got := last(e.user, q2); len(got) != 1 || got[q2] == "" {
		t.Errorf("asking about q2 alone answered %v", got)
	}
	for name, got := range map[string]map[string]string{
		"no user":      last(""),
		"no questions": last(e.user),
	} {
		if len(got) != 0 {
			t.Errorf("%s: answered %v, want nothing", name, got)
		}
	}

	// It is the most recent time that counts, not the first.
	first, err := e.st.LastPlayed(bg, e.user, []string{q1, q2})
	if err != nil {
		t.Fatal(err)
	}
	e.play(t, q1, e.food, e.user, nil, nil)
	later, err := e.st.LastPlayed(bg, e.user, []string{q1, q2})
	if err != nil {
		t.Fatal(err)
	}
	if !later[q1].After(first[q1]) {
		t.Errorf("playing q1 again left its time at %v, was %v: it must move forward", later[q1], first[q1])
	}
	if !later[q2].Equal(first[q2]) {
		t.Errorf("playing q1 moved q2's time from %v to %v", first[q2], later[q2])
	}
	if !later[q1].After(later[q2]) {
		t.Error("q1 was played after q2, but is not shown as the more recent")
	}
}

func TestTieBreakerTopUpsFollowTheRegionToo(t *testing.T) {
	e := newEnv(t)
	g1 := e.write(t, wordings[0])
	g2 := e.write(t, wordings[1])
	k1 := e.write(t, wordings[2], inRegion("KE"))
	n1 := e.write(t, wordings[3], inRegion("NG"))
	d1 := e.write(t, wordings[4], inRegion("KE"), withStatus("draft"))

	draw := func(region string, exclude []string, n int) []string {
		t.Helper()
		ids, err := e.st.RandomApprovedQuestionIDs(bg, exclude, n, region)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(ids)
		return ids
	}
	sorted := func(ids ...string) []string { slices.Sort(ids); return ids }

	if got := draw("", nil, 10); !slices.Equal(got, sorted(g1, g2)) {
		t.Errorf("with no region, drew %v, want only the two for everyone", got)
	}
	if got := draw("KE", nil, 10); !slices.Equal(got, sorted(g1, g2, k1)) {
		t.Errorf("for Kenya, drew %v, want the two for everyone and Kenya's, and not Nigeria's or the draft", got)
	}
	if got := draw("KE", []string{g1}, 10); !slices.Equal(got, sorted(g2, k1)) {
		t.Errorf("excluding a question still drew %v", got)
	}
	if got := draw("KE", nil, 1); len(got) != 1 {
		t.Errorf("asked for one, drew %v", got)
	}
	for _, id := range append(draw("KE", nil, 10), draw("", nil, 10)...) {
		if id == n1 || id == d1 {
			t.Fatalf("drew %s, which is never asked of a player in these regions", id)
		}
	}
}
