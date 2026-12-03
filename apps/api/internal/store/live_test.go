package store_test

import (
	"testing"

	"github.com/dennisobel/gameshow/apps/api/internal/spin"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// finished records a whole finished match, as the live server does at the end of one.
func (e *env) finished(t *testing.T, p1 string, p2 *string, s1, s2 int, winner *int) {
	t.Helper()
	cat, err := e.st.CategoryBySlug(bg, e.food)
	if err != nil {
		t.Fatal(err)
	}
	q := e.write(t, "Name something on a finished board number "+spin.NewShareCode(5)+".")
	game, err := e.st.CreateGame(bg, store.NewGame{ShareCode: spin.NewShareCode(6), CategoryID: cat.ID, Rounds: 1, Seed: 1, QuestionIDs: []string{q}, Config: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	mode := "live"
	if p2 == nil {
		mode = "bot"
	}
	m, err := e.st.CreateMatch(bg, store.NewMatch{GameID: game.ID, HostID: &p1, P1User: &p1, P2User: p2, P1Name: "Wanjiru", P2Name: "Otieno", P2IsBot: p2 == nil, Mode: mode})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.FinishMatch(bg, m.ID, s1, s2, winner); err != nil {
		t.Fatal(err)
	}
}

func TestRecentResultsAreGamesBetweenTwoPeopleNewestFirst(t *testing.T) {
	e := newEnv(t)
	friend, _ := e.st.CreateGuest(bg, "Otieno", 0)
	zero, one := 0, 1

	e.finished(t, e.user, &friend.ID, 120, 80, &zero) // a real game
	e.finished(t, e.user, nil, 90, 40, &zero)         // against the computer: not listed
	e.finished(t, e.user, &e.user, 50, 60, &one)      // against themselves in two tabs: not listed
	e.finished(t, e.user, &friend.ID, 30, 70, &one)   // the newest real game

	got, err := e.st.RecentResults(bg, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("recent = %d results, want the 2 games between two people: %+v", len(got), got)
	}
	if got[0].Players[0].Score != 30 || got[0].Winner == nil || *got[0].Winner != 1 || got[1].Players[0].Score != 120 {
		t.Errorf("recent = %+v, want the newest first", got)
	}
	if got[0].Category != "Food & Drink" || got[0].Players[1].Name != "Otieno" {
		t.Errorf("recent[0] = %+v", got[0])
	}
	if few, _ := e.st.RecentResults(bg, 1); len(few) != 1 {
		t.Errorf("a limit of 1 gave %d", len(few))
	}
}

func TestAPlayersRecordCountsTheirOwnFinishedGames(t *testing.T) {
	e := newEnv(t)
	friend, _ := e.st.CreateGuest(bg, "Otieno", 0)
	zero, one := 0, 1

	e.finished(t, e.user, &friend.ID, 120, 80, &zero) // won, as host
	e.finished(t, friend.ID, &e.user, 70, 95, &one)   // won, as the friend who joined
	e.finished(t, e.user, nil, 40, 90, &one)          // lost to the computer
	e.finished(t, e.user, &e.user, 60, 50, &zero)     // two tabs: one game, not two

	got, err := e.st.Record(bg, e.user)
	if err != nil {
		t.Fatal(err)
	}
	if got.Played != 4 || got.Won != 3 || got.Best != 120 {
		t.Errorf("record = %+v, want 4 played, 3 won, best 120", got)
	}
	if none, _ := e.st.Record(bg, (func() string { g, _ := e.st.CreateGuest(bg, "New", 0); return g.ID })()); none != (store.PlayerRecord{}) {
		t.Errorf("a new player's record = %+v, want all zero", none)
	}
}
