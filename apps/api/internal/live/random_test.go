package live

import (
	"fmt"
	"testing"
)

// Plays many whole matches with random behaviour from both seats, random
// disconnects and random delays, and checks that the rules still hold at every
// step. Hand-written scenarios only find the bugs their author imagined; this
// finds the ones nobody did.

func TestRandomMatchesKeepTheirInvariants(t *testing.T) {
	for seed := uint64(1); seed <= 250; seed++ {
		runRandomMatch(t, seed)
	}
}

func runRandomMatch(t *testing.T, seed uint64) {
	t.Helper()
	rng := newRNG(seed * 7919)
	e := New(DefaultTimings(), testDeck(), newRNG(seed), []string{"easy", "medium", "hard", "insane"}[seed%4])
	e.Seat(0, PlayerInfo{Name: "A"}, true)
	vsComputer := seed%3 == 0
	e.Seat(1, PlayerInfo{Name: "B"}, !vsComputer)

	now := int64(10_000_000)
	e.SetConnected(0, true, now)
	if !vsComputer {
		e.SetConnected(1, true, now)
	}
	if err := e.Start(now); err != nil {
		t.Fatalf("seed %d: start: %v", seed, err)
	}

	const maxSteps = 6000
	for step := 0; e.Screen() != ScreenResult; step++ {
		if step >= maxSteps {
			t.Fatalf("seed %d: the match was still going after %d steps (screen=%s paused=%v)", seed, step, e.Screen(), e.Paused())
		}

		seat := rng.IntN(2)
		switch roll := rng.IntN(20); {
		case roll < 5:
			// Any button, including two that do not exist.
			_ = e.Lock(seat, rng.IntN(7)-1, now)
		case roll == 5:
			e.Choosing(seat, now)
		case roll == 6:
			_ = e.Freeze(seat, now)
		case roll == 7 && !vsComputer:
			e.SetConnected(seat, rng.IntN(3) == 0, now)
		case roll == 8:
			if e.Paused() {
				if rng.IntN(2) == 0 {
					_ = e.Decide(seat, []string{"wait", "bot"}[rng.IntN(2)], now)
				} else {
					e.SetConnected(seat, true, now)
				}
			}
		default:
			if due := e.NextDue(); due != 0 && rng.IntN(3) != 0 {
				now = max(now, due)
			} else {
				now += int64(rng.IntN(3000))
			}
			e.Tick(now)
		}
		// A match in which everybody has left for good would never end; bring
		// people back now and then so the run can complete.
		if e.Paused() && rng.IntN(6) == 0 {
			e.SetConnected(0, true, now)
			e.SetConnected(1, true, now)
		}

		checkInvariants(t, e, now, fmt.Sprintf("seed %d step %d", seed, step))
	}

	// At the end, the books must balance: every point on the scoreboard was
	// awarded by a recorded round.
	var byPlayer [2]int
	for _, h := range e.history {
		if h.Winner >= 0 {
			byPlayer[h.Winner] += h.Points
			if h.Answer == "" || h.Points <= 0 {
				t.Fatalf("seed %d: a round was won with no answer or no points: %+v", seed, h)
			}
		} else if h.Points != 0 || h.Stolen {
			t.Fatalf("seed %d: a round nobody won has points or a steal: %+v", seed, h)
		}
	}
	if byPlayer != e.Scores() {
		t.Fatalf("seed %d: scores %v do not match the sum of rounds %v", seed, e.Scores(), byPlayer)
	}
	if w, ok := e.Outcome(); ok && w >= 0 {
		if e.players[w].Score < e.players[other(w)].Score {
			t.Fatalf("seed %d: seat %d was declared the winner with a lower score %v", seed, w, e.Scores())
		}
	}
}

func checkInvariants(t *testing.T, e *Engine, now int64, where string) {
	t.Helper()

	for s := 0; s < 2; s++ {
		if e.players[s].Score < 0 {
			t.Fatalf("%s: negative score", where)
		}
		if e.players[s].Streak < 0 {
			t.Fatalf("%s: negative streak", where)
		}
	}

	if r := e.round; r != nil && e.screen == ScreenRound {
		scoring, held := 0, 0
		for _, tile := range r.Tiles {
			switch tile.Kind {
			case TileWon, TileStolen:
				scoring++
			case TileHeld:
				held++
			}
		}
		if scoring > 1 {
			t.Fatalf("%s: %d tiles scored in one round; a round has at most one winner", where, scoring)
		}
		if (r.Winner >= 0) != (scoring == 1) {
			t.Fatalf("%s: winner=%d but %d scoring tiles", where, r.Winner, scoring)
		}
		if held > 1 || (held == 1 && (r.Held == nil || r.Winner >= 0)) {
			t.Fatalf("%s: %d tiles held with winner=%d", where, held, r.Winner)
		}
		if r.Stolen && (r.Held == nil || r.Winner != other(r.Held.Seat)) {
			t.Fatalf("%s: a round marked stolen was not won by the player with the reply", where)
		}

		// One answer per player per round, and no answer locked twice.
		seats, tiles := map[int]bool{}, map[int]bool{}
		for _, s := range r.Subs {
			if seats[s.Seat] {
				t.Fatalf("%s: seat %d locked twice in one round", where, s.Seat)
			}
			if tiles[s.Tile] {
				t.Fatalf("%s: board slot %d was locked twice", where, s.Tile+1)
			}
			seats[s.Seat], tiles[s.Tile] = true, true
			if r.Options[s.Option] != s.Tile {
				t.Fatalf("%s: a locked answer points at the wrong board slot", where)
			}
		}
		// Until the board is turned over, the only slots face up are ones a
		// player locked.
		if r.Phase != PhaseBoardReveal && r.Phase != PhaseDone {
			for i, tile := range r.Tiles {
				if tile.Kind != TileHidden && !tiles[i] {
					t.Fatalf("%s: board slot %d is face up (%s) though nobody locked it", where, i+1, tile.Kind)
				}
			}
		}
		if r.answerOpen() && r.Deadline == 0 {
			t.Fatalf("%s: answers are open with no clock", where)
		}
	}

	// Nothing a phone should not know may be in its view.
	for viewer := 0; viewer < 2; viewer++ {
		v := e.View(viewer, now)
		if v.Round == nil {
			continue
		}
		r := e.round
		for i, tile := range v.Round.Tiles {
			if tile.Kind == TileHidden && v.Round.Def.Question.Answers[i].Text != "" {
				t.Fatalf("%s: viewer %d was told the text of a face-down answer", where, viewer)
			}
		}
		if (r.Phase == PhaseQuestion || r.Phase == PhaseCountdown) != (len(v.Round.Options) == 0) {
			t.Fatalf("%s: viewer %d has %d choices during %s", where, viewer, len(v.Round.Options), r.Phase)
		}
		for i, o := range v.Round.Options {
			if o.Tile != nil && (*o.Tile != r.Options[i] || r.Tiles[*o.Tile].Kind == TileHidden) {
				t.Fatalf("%s: viewer %d was told where a face-down choice sits", where, viewer)
			}
		}
		for i, s := range r.Subs {
			sv := v.Round.Subs[i]
			if !s.Revealed && s.Seat != viewer && sv.Option != nil {
				t.Fatalf("%s: viewer %d was told another player's unrevealed answer", where, viewer)
			}
			if sv.Tile != nil && r.Tiles[s.Tile].Kind == TileHidden {
				t.Fatalf("%s: viewer %d was told where a face-down answer sits", where, viewer)
			}
		}
	}
}
