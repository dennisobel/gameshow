package httpx

import (
	"context"
	"log/slog"
	"slices"
	"testing"

	"github.com/dennisobel/gameshow/apps/api/internal/config"
	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
	"github.com/dennisobel/gameshow/apps/api/internal/testdb"
)

// A rematch is the one place a room asks for a board after it has been created, so it must
// carry the region the host asked for and what the host has since played. (Whether the room
// can be played through to a rematch is covered by the live package and by the browser run;
// what is tested here is the board a rematch is dealt.) Needs a real Postgres, as the other
// database tests do.
func TestARematchIsDealtFromTheRegionTheHostAskedFor(t *testing.T) {
	st := testdb.New(t)
	ctx := context.Background()
	host, err := st.CreateGuest(ctx, "Host", 0)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := st.CreateCategory(ctx, "Home", "", "#ff9f43")
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CategoryBySlug(ctx, cat.Slug)
	if err != nil {
		t.Fatal(err)
	}

	everyone := []string{
		"Name something people keep in a kitchen drawer.",
		"Name something people forget when they leave the house.",
		"Name something people do the moment they wake up.",
		"Name a reason someone might be late for work.",
		"Name something people lose inside their own house.",
		"Name something people do while waiting in a queue.",
	}
	kenya := []string{
		"Name something you smell at a Nairobi bus stage.",
		"Name something sold from a kiosk on a Kenyan roadside.",
		"Name a reason a matatu is late in the rain.",
		"Name something people argue about at a Kenyan wedding.",
		"Name something served at a Nairobi nyama choma joint.",
		"Name a stage name a Kenyan matatu might have.",
	}
	for _, c := range []struct {
		prompts []string
		region  string
	}{{everyone, ""}, {kenya, "KE"}} {
		for _, p := range c.prompts {
			in := editorial.QuestionInput{
				Category: cat.Slug, Prompt: p, Region: c.region, Difficulty: "easy", Status: "approved",
				Answers: []editorial.AnswerInput{{Text: "Alpha", Points: 30}, {Text: "Bravo", Points: 24}, {Text: "Charlie", Points: 18}, {Text: "Delta", Points: 12}, {Text: "Echo", Points: 6}},
			}
			if problems := in.Validate(); len(problems) > 0 {
				t.Fatalf("%q: %v", p, problems)
			}
			if _, err := st.CreateQuestion(ctx, in, host.ID); err != nil {
				t.Fatal(err)
			}
		}
	}

	srv := New(config.Config{Env: "test", JWTSecret: []byte("test-secret-test-secret-test-secret-0123456789")}, st, slog.New(slog.DiscardHandler))

	// what a rematch dealt: where it says its questions are from, and which they are
	deal := func(asked string) (region string, prompts []string, gameID string) {
		t.Helper()
		_, info, err := srv.rematch(host.ID, cat.Slug, 5, "medium", asked)(ctx)
		if err != nil {
			t.Fatalf("rematch asking for %q: %v", asked, err)
		}
		game, _, err := st.GameByCode(ctx, info.ShareCode)
		if err != nil {
			t.Fatal(err)
		}
		qs, err := st.QuestionsWithAnswers(ctx, game.QuestionIDs)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range qs {
			prompts = append(prompts, q.Prompt)
		}
		return info.Region, prompts, game.ID
	}
	kenyan := func(prompts []string) int {
		n := 0
		for _, p := range prompts {
			if slices.Contains(kenya, p) {
				n++
			}
		}
		return n
	}

	// Asked for Kenya, the rematch is Kenyan and says so; asked for nothing, it is neither.
	region, prompts, _ := deal("KE")
	if region != "KE" || kenyan(prompts) != 3 {
		t.Errorf("a rematch for Kenya says %q and asks %d Kenyan questions (%q), want KE and 3", region, kenyan(prompts), prompts)
	}
	region, prompts, _ = deal("")
	if region != "" || kenyan(prompts) != 0 {
		t.Errorf("a rematch for nobody in particular says %q and asks %d Kenyan questions (%q), want none", region, kenyan(prompts), prompts)
	}

	// The host plays the board they were dealt; the rematch is not that board.
	first := dealBoard(t, srv, host.ID, cat.Slug, "KE")
	for i, id := range first.QuestionIDs {
		play(t, st, host.ID, row.ID, id, i)
	}
	_, again, _ := deal("KE")
	played := map[string]bool{}
	qs, err := st.QuestionsWithAnswers(ctx, first.QuestionIDs)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range qs {
		played[q.Prompt] = true
	}
	for _, p := range again {
		if played[p] {
			t.Errorf("a rematch asks %q, which the host has just played, with unplayed questions left", p)
		}
	}
	if kenyan(again) != 3 {
		t.Errorf("the rematch asks %d Kenyan questions, want 3", kenyan(again))
	}
}

func dealBoard(t *testing.T, srv *Server, uid, category, region string) store.Game {
	t.Helper()
	game, _, err := srv.spinGame(context.Background(), uid, category, 5, "medium", region)
	if err != nil {
		t.Fatal(err)
	}
	return game
}

// play records that the user played this question, against the computer.
func play(t *testing.T, st *store.Store, uid, categoryID, questionID string, n int) {
	t.Helper()
	ctx := context.Background()
	game, err := st.CreateGame(ctx, store.NewGame{
		ShareCode: "PLAY" + string(rune('A'+n)) + "X", CategoryID: categoryID, Rounds: 1, Seed: 1,
		QuestionIDs: []string{questionID}, Config: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.CreateMatch(ctx, store.NewMatch{
		GameID: game.ID, HostID: &uid, P1User: &uid, P1Name: "P1", P2Name: "Computer", P2IsBot: true, Mode: "bot",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CloseRound(ctx, store.RoundResult{MatchID: m.ID, RoundNo: 1, QuestionID: questionID, Points: 10}); err != nil {
		t.Fatal(err)
	}
}
