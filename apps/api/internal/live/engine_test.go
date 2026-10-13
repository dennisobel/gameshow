package live

import (
	"sort"
	"testing"
)

// ------------------------------------------------------------------ fixtures

func board(names ...string) []Answer {
	points := []int{30, 25, 20, 15, 10, 5}
	out := make([]Answer, len(names))
	for i, n := range names {
		out[i] = Answer{ID: "a" + itoa(i+1), Rank: i + 1, Text: n, Points: points[i]}
	}
	return out
}

func testDeck() Deck {
	return Deck{
		Rounds: []Round{
			{QuestionID: "q1", Prompt: "Name something people forget when leaving the house.", Kind: KindNormal, Multiplier: 1, Seconds: 15,
				Answers: board("Keys", "Phone", "Wallet", "Umbrella", "Lights")},
			{QuestionID: "q2", Prompt: "Name a fruit.", Kind: KindDouble, Multiplier: 2, Seconds: 15,
				Answers: board("Apple", "Banana", "Mango", "Orange", "Grapes")},
			{QuestionID: "q3", Prompt: "Name a pet.", Kind: KindFinal, Multiplier: 3, Seconds: 15,
				Answers: board("Dog", "Cat", "Fish", "Bird", "Rabbit")},
		},
		Sudden: []Round{
			{QuestionID: "s1", Prompt: "Name a colour.", Kind: KindSudden, Multiplier: 1, Seconds: 15,
				Answers: board("Red", "Blue", "Green", "Yellow", "Black")},
			{QuestionID: "s2", Prompt: "Name a day.", Kind: KindSudden, Multiplier: 1, Seconds: 15,
				Answers: board("Monday", "Friday", "Sunday", "Saturday", "Tuesday")},
		},
	}
}

// The board slots of the first test question, by name. Slot 0 is the top answer.
const (
	keys = iota
	phoneSlot
	wallet
	umbrella
	lights
)

type clock struct{ now int64 }

func (c *clock) tick(e *Engine, ms int64) {
	c.now += ms
	e.Tick(c.now)
}

// untilDue steps to the next moment the engine cares about, repeatedly, until
// done reports true. It fails the test rather than spinning forever.
func (c *clock) until(t *testing.T, e *Engine, what string, done func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if done() {
			return
		}
		due := e.NextDue()
		if due == 0 {
			t.Fatalf("waiting for %s but the engine has nothing scheduled (screen=%s phase=%s)", what, e.screen, phase(e))
		}
		c.now = max(c.now, due)
		e.Tick(c.now)
	}
	t.Fatalf("gave up waiting for %s (screen=%s phase=%s)", what, e.screen, phase(e))
}

func newMatch(t *testing.T) (*Engine, *clock) {
	t.Helper()
	e := New(DefaultTimings(), testDeck(), newRNG(7), "medium")
	e.Seat(0, PlayerInfo{Name: "Nairobi", Avatar: 1}, true)
	e.Seat(1, PlayerInfo{Name: "Mombasa", Avatar: 4}, true)
	c := &clock{now: 1_000_000}
	e.SetConnected(0, true, c.now)
	e.SetConnected(1, true, c.now)
	return e, c
}

// faceoff starts the match and runs the show up to the moment answers open.
func faceoff(t *testing.T) (*Engine, *clock) {
	t.Helper()
	e, c := newMatch(t)
	if err := e.Start(c.now); err != nil {
		t.Fatalf("start: %v", err)
	}
	c.until(t, e, "the face-off", func() bool { return e.round != nil && e.round.Phase == PhaseFaceoff })
	return e, c
}

func phase(e *Engine) Phase {
	if e.round == nil {
		return ""
	}
	return e.round.Phase
}

// pick presses the button that stands for a board slot. Only a test can aim like
// this: a player is never told which button is which slot.
func pick(e *Engine, seat, tile int, now int64) error {
	return e.Lock(seat, e.round.optionOf(tile), now)
}

func mustPick(t *testing.T, e *Engine, seat, tile int, now int64) {
	t.Helper()
	if err := pick(e, seat, tile, now); err != nil {
		t.Fatalf("seat %d locking board slot %d: %v", seat, tile+1, err)
	}
}

// replyWindow runs the show until the other player is asked for their reply.
func replyWindow(t *testing.T, e *Engine, c *clock) {
	t.Helper()
	c.until(t, e, "the reply window", func() bool { return phase(e) == PhaseSteal && e.round.StealOpen })
}

// ----------------------------------------------------------------------- tests

func TestStartNeedsBothPlayers(t *testing.T) {
	e := New(DefaultTimings(), testDeck(), newRNG(1), "medium")
	e.Seat(0, PlayerInfo{Name: "A"}, true)
	e.SetConnected(0, true, 1)
	if err := e.Start(1); err != ErrNeedBothSeats {
		t.Fatalf("starting alone: got %v, want ErrNeedBothSeats", err)
	}
	e.Seat(1, PlayerInfo{Name: "B"}, true)
	if err := e.Start(1); err != ErrNeedBothSeats {
		t.Fatalf("starting before the second player connected: got %v", err)
	}
	e.SetConnected(1, true, 1)
	if err := e.Start(1); err != nil {
		t.Fatalf("both here: %v", err)
	}
	if e.Screen() != ScreenIntro {
		t.Fatalf("screen = %s, want intro", e.Screen())
	}
}

// --------------------------------------------------------------- the choices

func TestTheChoicesAreTheBoardInAShuffledOrder(t *testing.T) {
	shuffled := false
	for seed := uint64(1); seed <= 20; seed++ {
		e := New(DefaultTimings(), testDeck(), newRNG(seed), "medium")
		e.Seat(0, PlayerInfo{Name: "A"}, true)
		e.Seat(1, PlayerInfo{Name: "B"}, true)
		c := &clock{now: 1_000_000}
		e.SetConnected(0, true, c.now)
		e.SetConnected(1, true, c.now)
		e.Start(c.now)
		c.until(t, e, "the face-off", func() bool { return phase(e) == PhaseFaceoff })

		got := append([]int(nil), e.round.Options...)
		for i, tile := range got {
			if tile != i {
				shuffled = true
			}
		}
		sort.Ints(got)
		for i, tile := range got {
			if tile != i {
				t.Fatalf("seed %d: the choices %v are not exactly the board's slots", seed, e.round.Options)
			}
		}
		if len(got) != len(e.round.Def.Answers) {
			t.Fatalf("seed %d: %d choices for a board of %d", seed, len(got), len(e.round.Def.Answers))
		}
	}
	if !shuffled {
		t.Fatalf("twenty rounds all offered the choices in board order; a button's position would give its rank away")
	}
}

// "Higher on the board" is decided by slot number, so a deck that arrives out of
// order must be put right before anything is played on it.
func TestTheBoardIsPutInRankOrder(t *testing.T) {
	d := Deck{Rounds: []Round{{QuestionID: "q", Prompt: "p", Kind: KindNormal, Answers: []Answer{
		{ID: "c", Rank: 3, Text: "Third", Points: 10},
		{ID: "a", Rank: 1, Text: "First", Points: 40},
		{ID: "b", Rank: 2, Text: "Second", Points: 20},
	}}}}
	e := New(DefaultTimings(), d, newRNG(1), "medium")
	for i, want := range []string{"First", "Second", "Third"} {
		if got := e.deck.Rounds[0].Answers[i].Text; got != want {
			t.Fatalf("slot %d = %q, want %q", i+1, got, want)
		}
	}
}

// ------------------------------------------------------------- who takes it

// The top answer cannot be beaten, so locking it first ends the round there.
func TestTheTopAnswerWinsTheRoundOutright(t *testing.T) {
	e, c := faceoff(t)

	c.now += 4000
	mustPick(t, e, 1, keys, c.now)
	if got := phase(e); got != PhaseReveal {
		t.Fatalf("the first lock should end the race: phase = %s", got)
	}
	// Nairobi locks 30ms later: on the board, but second.
	mustPick(t, e, 0, phoneSlot, c.now+30)

	sawReply := false
	c.until(t, e, "the round to be decided", func() bool {
		sawReply = sawReply || phase(e) == PhaseHeld || phase(e) == PhaseSteal
		return phase(e) == PhaseCorrect
	})
	if sawReply {
		t.Fatalf("nothing ranks above the top answer; no reply should have been offered")
	}
	if e.round.Winner != 1 || e.round.Stolen {
		t.Fatalf("winner = seat %d stolen=%v, want seat 1 outright", e.round.Winner, e.round.Stolen)
	}
	if e.Scores() != [2]int{0, 30} {
		t.Fatalf("scores = %v, want [0 30]", e.Scores())
	}
	if tile := e.round.Tiles[keys]; tile.Kind != TileWon || tile.By != 1 {
		t.Fatalf("the top slot = %+v, want won by seat 1", tile)
	}

	c.until(t, e, "the slower answer to be shown", func() bool { return phase(e) == PhaseLate })
	if tile := e.round.Tiles[phoneSlot]; tile.Kind != TileLate || tile.By != 0 {
		t.Fatalf("the slower answer should be turned over as late, got %+v", tile)
	}
	if e.players[0].Score != 0 {
		t.Fatalf("a late answer must not score")
	}
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if e.Scores() != [2]int{0, 30} {
		t.Fatalf("scores after the round = %v, want [0 30]", e.Scores())
	}
}

// The same answers, the other way round in time: whoever reaches the server
// first is first, whichever seat they hold.
func TestOrderDecidesNotSeatNumber(t *testing.T) {
	for _, first := range []int{0, 1} {
		e, c := faceoff(t)
		c.now += 2500
		mustPick(t, e, first, keys, c.now)
		// The same answer 5ms later is refused: it is already locked.
		if err := pick(e, other(first), keys, c.now+5); err != ErrTaken {
			t.Fatalf("first=%d: the same answer locked second: got %v, want ErrTaken", first, err)
		}
		c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
		if e.history[0].Winner != first {
			t.Fatalf("first=%d: winner = %d", first, e.history[0].Winner)
		}
		if e.players[other(first)].Score != 0 || e.players[first].Score != 30 {
			t.Fatalf("first=%d: scores = %v", first, e.Scores())
		}
	}
}

func TestAnAnswerThatIsNotTheTopOneIsHeldAndCanBeBeaten(t *testing.T) {
	e, c := faceoff(t)
	c.now += 3000
	mustPick(t, e, 0, wallet, c.now) // third on the board

	c.until(t, e, "the answer to go on the board", func() bool { return phase(e) == PhaseHeld })
	if tile := e.round.Tiles[wallet]; tile.Kind != TileHeld || tile.By != 0 || tile.Points != 20 {
		t.Fatalf("the first answer = %+v, want held by seat 0 for 20", tile)
	}
	if e.round.Winner != -1 || e.Scores() != [2]int{0, 0} {
		t.Fatalf("nothing is won yet: winner=%d scores=%v", e.round.Winner, e.Scores())
	}

	replyWindow(t, e, c)
	if e.round.StealBy != 1 {
		t.Fatalf("the reply belongs to seat %d, want seat 1", e.round.StealBy)
	}
	if e.round.Deadline != c.now+e.tm.StealWindow || e.round.FrozenAt != 0 {
		t.Fatalf("the reply needs its own running clock: deadline in %d ms, frozen=%d", e.round.Deadline-c.now, e.round.FrozenAt)
	}
	// Only the player with the reply may answer, and not with the answer already up.
	if err := pick(e, 0, keys, c.now+1); err != ErrNotYours {
		t.Fatalf("the first player answering again: got %v, want ErrNotYours", err)
	}
	if err := pick(e, 1, wallet, c.now+1); err != ErrTaken {
		t.Fatalf("replying with the held answer itself: got %v, want ErrTaken", err)
	}

	c.now += 2000
	mustPick(t, e, 1, phoneSlot, c.now) // second on the board: higher than third
	c.until(t, e, "the reply to land", func() bool { return phase(e) == PhaseCorrect })
	if e.round.Winner != 1 || !e.round.Stolen {
		t.Fatalf("winner=%d stolen=%v, want the round stolen by seat 1", e.round.Winner, e.round.Stolen)
	}
	if e.Scores() != [2]int{0, 25} {
		t.Fatalf("scores = %v, want [0 25]: the winner scores their own answer", e.Scores())
	}
	if tile := e.round.Tiles[phoneSlot]; tile.Kind != TileStolen || tile.By != 1 {
		t.Fatalf("the winning reply = %+v, want stolen by seat 1", tile)
	}
	if tile := e.round.Tiles[wallet]; tile.Kind != TileBeaten || tile.By != 0 {
		t.Fatalf("the answer that was held = %+v, want beaten, still seat 0's", tile)
	}
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if rec := e.history[0]; rec.Winner != 1 || rec.Points != 25 || !rec.Stolen || rec.Answer != "Phone" {
		t.Fatalf("round record = %+v", rec)
	}
}

func TestAReplyThatRanksLowerLeavesTheRoundWithWhoeverWasFirst(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 0, phoneSlot, c.now+3000) // second on the board
	replyWindow(t, e, c)
	mustPick(t, e, 1, umbrella, c.now+1500) // fourth: not enough

	c.until(t, e, "the reply to fall short", func() bool { return phase(e) == PhaseWrong })
	if len(e.round.Struck) != 1 || e.round.Struck[0] != 1 {
		t.Fatalf("struck = %v, want [1]", e.round.Struck)
	}
	if tile := e.round.Tiles[umbrella]; tile.Kind != TileShort || tile.By != 1 {
		t.Fatalf("the reply = %+v, want short, seat 1's", tile)
	}
	if e.round.Winner != -1 {
		t.Fatalf("the round is not handed over until the reply has been shown")
	}

	c.until(t, e, "the round to go to the first player", func() bool { return phase(e) == PhaseCorrect })
	if e.round.Winner != 0 || e.round.Stolen || e.round.IsSteal {
		t.Fatalf("winner=%d stolen=%v isSteal=%v, want seat 0 keeping it", e.round.Winner, e.round.Stolen, e.round.IsSteal)
	}
	if e.round.Current != e.round.Held {
		t.Fatalf("the answer on stage should be the one that held")
	}
	if e.Scores() != [2]int{25, 0} {
		t.Fatalf("scores = %v, want [25 0]", e.Scores())
	}
	if tile := e.round.Tiles[phoneSlot]; tile.Kind != TileWon || tile.By != 0 {
		t.Fatalf("the held answer = %+v, want won by seat 0", tile)
	}
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if rec := e.history[0]; rec.Winner != 0 || rec.Points != 25 || rec.Stolen || rec.Answer != "Phone" {
		t.Fatalf("round record = %+v", rec)
	}
}

func TestNoReplyInTimeLeavesTheRoundWithWhoeverWasFirst(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 1, wallet, c.now+2000)
	replyWindow(t, e, c)
	deadline := e.round.Deadline

	c.until(t, e, "time up", func() bool { return phase(e) == PhaseTimeUp })
	if c.now < deadline {
		t.Fatalf("time was called early: now=%d deadline=%d", c.now, deadline)
	}
	if err := pick(e, 0, keys, c.now); err != ErrNotAccepting {
		t.Fatalf("a reply after time was called: got %v, want ErrNotAccepting", err)
	}
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if rec := e.history[0]; rec.Winner != 1 || rec.Points != 20 || rec.Stolen {
		t.Fatalf("round record = %+v, want seat 1 keeping it for 20", rec)
	}
	if e.Scores() != [2]int{0, 20} {
		t.Fatalf("scores = %v", e.Scores())
	}
}

// Two presses a few milliseconds apart. The second one in is never first, but it
// is not thrown away either: it is that player's reply.
func TestAnAnswerAlreadyInIsUsedAsTheReply(t *testing.T) {
	cases := []struct {
		name          string
		first, second int // board slots
		winner        int
		points        int
		stolen        bool
	}{
		{"the second answer ranks higher", wallet, keys, 1, 30, true},
		{"the second answer ranks lower", phoneSlot, lights, 0, 25, false},
	}
	for _, tc := range cases {
		e, c := faceoff(t)
		c.now += 3000
		mustPick(t, e, 0, tc.first, c.now)
		mustPick(t, e, 1, tc.second, c.now+40) // arrived while the first was being turned over

		c.until(t, e, "the reply", func() bool { return phase(e) == PhaseSteal })
		if e.round.StealOpen {
			t.Fatalf("%s: the reply is already in; no window should open", tc.name)
		}
		if err := pick(e, 1, umbrella, c.now); err == nil {
			t.Fatalf("%s: a player gets one answer, not a second go at the reply", tc.name)
		}
		c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
		rec := e.history[0]
		if rec.Winner != tc.winner || rec.Points != tc.points || rec.Stolen != tc.stolen {
			t.Fatalf("%s: round record = %+v", tc.name, rec)
		}
		if got := e.players[tc.winner].Score; got != tc.points || e.players[other(tc.winner)].Score != 0 {
			t.Fatalf("%s: scores = %v", tc.name, e.Scores())
		}
	}
}

// Pressing the very same button a moment after the other player is not a second
// answer. It is refused, and that player still gets their reply.
func TestTheSameAnswerSecondIsRefusedAndTheReplyStaysOpen(t *testing.T) {
	e, c := faceoff(t)
	c.now += 3000
	mustPick(t, e, 0, wallet, c.now)
	if err := pick(e, 1, wallet, c.now+20); err != ErrTaken {
		t.Fatalf("the same answer 20ms later: got %v, want ErrTaken", err)
	}
	replyWindow(t, e, c)
	mustPick(t, e, 1, keys, c.now+500)
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if rec := e.history[0]; rec.Winner != 1 || !rec.Stolen {
		t.Fatalf("round record = %+v, want seat 1 stealing it", rec)
	}
}

func TestNobodyAnsweringRunsOutTheClock(t *testing.T) {
	e, c := faceoff(t)
	deadline := e.round.Deadline
	c.until(t, e, "time up", func() bool { return phase(e) == PhaseTimeUp })
	if c.now < deadline {
		t.Fatalf("time was called early: now=%d deadline=%d", c.now, deadline)
	}
	c.until(t, e, "the board to be revealed", func() bool { return phase(e) == PhaseBoardReveal })
	for _, tile := range e.round.Tiles {
		if tile.Kind != TileBoard {
			t.Fatalf("every unclaimed answer should flip, got %s", tile.Kind)
		}
	}
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if rec := e.history[0]; rec.Winner != -1 || rec.Points != 0 || e.Scores() != [2]int{0, 0} {
		t.Fatalf("round record = %+v scores = %v, want nobody scoring", rec, e.Scores())
	}
}

func TestAnAnswerAfterTheRaceIsOverIsRefused(t *testing.T) {
	e, c := faceoff(t)
	c.now += 2000
	mustPick(t, e, 0, keys, c.now)
	// Wait out the reveal; a lock now arrives too late to count for anything.
	c.until(t, e, "the round to be decided", func() bool { return phase(e) == PhaseCorrect })
	if err := pick(e, 1, phoneSlot, c.now); err != ErrNotAccepting {
		t.Fatalf("late lock: got %v, want ErrNotAccepting", err)
	}

	// Nor may the reply be sent before its window opens.
	e, c = faceoff(t)
	mustPick(t, e, 0, wallet, c.now+2000)
	c.until(t, e, "the answer to go on the board", func() bool { return phase(e) == PhaseHeld })
	if err := pick(e, 1, keys, c.now); err != ErrNotAccepting {
		t.Fatalf("a reply before the window opened: got %v, want ErrNotAccepting", err)
	}
}

func TestOneLockPerPlayerAndOnlyRealChoices(t *testing.T) {
	e, c := faceoff(t)
	for _, bad := range []int{-1, len(e.round.Options), 99} {
		if err := e.Lock(0, bad, c.now); err != ErrBadChoice {
			t.Fatalf("button %d: got %v, want ErrBadChoice", bad, err)
		}
	}
	if phase(e) != PhaseFaceoff || len(e.round.Subs) != 0 {
		t.Fatalf("a button that does not exist must not move the round")
	}
	mustPick(t, e, 0, umbrella, c.now)
	if err := pick(e, 0, keys, c.now+1); err != ErrAlreadyLocked {
		t.Fatalf("a second lock from the same player: got %v, want ErrAlreadyLocked", err)
	}
}

// ----------------------------------------------------------------- scoring

func TestDoubleAndFinalRoundsMultiplyOnce(t *testing.T) {
	cases := []struct {
		round int
		tile  int
		want  int
	}{
		{1, 0, 30 * 2}, // double, top answer
		{2, 0, 30 * 3}, // final, top answer
		{1, 2, 20 * 2}, // double, an answer that is held and then kept
	}
	for _, tc := range cases {
		e, c := newMatch(t)
		e.Start(c.now)
		e.roundIndex = tc.round
		e.beginRound(c.now)
		c.until(t, e, "the face-off", func() bool { return phase(e) == PhaseFaceoff })
		mustPick(t, e, 0, tc.tile, c.now+500)
		c.until(t, e, "the round to be won", func() bool { return phase(e) == PhaseCorrect })
		if got := e.players[0].Score; got != tc.want {
			t.Fatalf("round %d slot %d: score = %d, want %d (the multiplier must be applied exactly once)", tc.round+1, tc.tile+1, got, tc.want)
		}
		if got := e.round.Tiles[tc.tile].Points; got != tc.want {
			t.Fatalf("round %d slot %d: tile points = %d, want %d", tc.round+1, tc.tile+1, got, tc.want)
		}
	}
}

func TestAThreeAnswerStreakDoublesThePoints(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)
	e.players[0].Streak = 2 // two in a row already
	c.until(t, e, "the face-off", func() bool { return phase(e) == PhaseFaceoff })
	mustPick(t, e, 0, keys, c.now+500)
	c.until(t, e, "the round to be won", func() bool { return phase(e) == PhaseCorrect })
	if got := e.players[0].Score; got != 60 {
		t.Fatalf("third in a row should score 2x: got %d, want 60", got)
	}
	if !e.round.StreakBonus {
		t.Fatalf("streak bonus flag not set")
	}
}

func TestLosingTheRoundBreaksTheStreak(t *testing.T) {
	e, c := faceoff(t)
	e.players[1].Streak = 2
	mustPick(t, e, 0, phoneSlot, c.now+500)
	replyWindow(t, e, c)
	mustPick(t, e, 1, lights, c.now+500)
	c.until(t, e, "the reply to fall short", func() bool { return phase(e) == PhaseWrong })
	if e.players[1].Streak != 0 {
		t.Fatalf("streak = %d, want 0 after a reply that fell short", e.players[1].Streak)
	}
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if e.players[0].Streak != 1 || e.players[1].Streak != 0 {
		t.Fatalf("streaks = %d and %d, want 1 and 0", e.players[0].Streak, e.players[1].Streak)
	}

	// A held answer that is beaten loses its streak too.
	e, c = faceoff(t)
	e.players[0].Streak = 2
	mustPick(t, e, 0, wallet, c.now+500)
	replyWindow(t, e, c)
	mustPick(t, e, 1, keys, c.now+500)
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })
	if e.players[0].Streak != 0 || e.players[1].Streak != 1 {
		t.Fatalf("streaks = %d and %d, want 0 and 1", e.players[0].Streak, e.players[1].Streak)
	}
}

// ------------------------------------------------------------ whole matches

func TestAWholeMatchRunsToAWinnerWithoutAnyoneTappingNext(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)

	for round := 0; round < 3; round++ {
		c.until(t, e, "the face-off", func() bool { return phase(e) == PhaseFaceoff })
		mustPick(t, e, 0, 0, c.now+300)
		// Every screen between rounds advances by itself.
		c.until(t, e, "the next round or the result", func() bool {
			return e.screen == ScreenResult || (e.screen == ScreenRound && phase(e) == PhaseFaceoff && len(e.round.Subs) == 0)
		})
	}
	if e.screen != ScreenResult {
		t.Fatalf("screen = %s, want result", e.screen)
	}
	w, ok := e.Outcome()
	if !ok || w != 0 {
		t.Fatalf("outcome = %d ok=%v, want seat 0 to win", w, ok)
	}
	// 30, then 30x2, then 30x3: the third in a row would double, but the final
	// round's own x3 is the larger and only one applies.
	if got := e.players[0].Score; got != 30+60+90 {
		t.Fatalf("final score = %d, want 180", got)
	}
}

func TestATieGoesToSuddenDeath(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)
	c.until(t, e, "round one", func() bool { return phase(e) == PhaseFaceoff })
	// Skip ahead to the end of the regular rounds with the scores level.
	e.roundIndex = len(e.deck.Rounds) - 1
	e.players[0].Score, e.players[1].Score = 40, 40
	e.round.Winner = -1
	e.afterRoundResult(c.now)
	if e.screen != ScreenSuddenIntro || e.sudden != 1 {
		t.Fatalf("screen=%s sudden=%d, want the sudden-death intro", e.screen, e.sudden)
	}
	c.until(t, e, "sudden death", func() bool { return phase(e) == PhaseFaceoff })
	if e.round.Def.Kind != KindSudden {
		t.Fatalf("kind = %s", e.round.Def.Kind)
	}
	mustPick(t, e, 1, 0, c.now+400)
	c.until(t, e, "the result", func() bool { return e.screen == ScreenResult })
	w, _ := e.Outcome()
	if w != 1 {
		t.Fatalf("sudden death winner = %d, want 1", w)
	}
}

func TestSuddenDeathWithNoWinnerTriesTheNextQuestionThenDraws(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)
	c.until(t, e, "round one", func() bool { return phase(e) == PhaseFaceoff })
	e.roundIndex = len(e.deck.Rounds) - 1
	e.players[0].Score, e.players[1].Score = 10, 10
	e.round.Winner = -1
	e.afterRoundResult(c.now)

	// Nobody answers either tie-breaker.
	c.until(t, e, "the result", func() bool { return e.screen == ScreenResult })
	if w, _ := e.Outcome(); w != outcomeDraw {
		t.Fatalf("outcome = %d, want a draw", w)
	}
	if e.sudden != 2 {
		t.Fatalf("sudden = %d, both tie-breakers should have been tried", e.sudden)
	}
}

// ---------------------------------------------------------- smaller actions

func TestFreezeAddsTimeOncePerPlayer(t *testing.T) {
	e, c := faceoff(t)
	before := e.round.Deadline
	if err := e.Freeze(0, c.now+100); err != nil {
		t.Fatal(err)
	}
	if e.round.Deadline != before+e.tm.Freeze {
		t.Fatalf("deadline moved by %d, want %d", e.round.Deadline-before, e.tm.Freeze)
	}
	if err := e.Freeze(0, c.now+200); err != ErrFreezeUsed {
		t.Fatalf("second freeze: got %v", err)
	}
	if err := e.Freeze(1, c.now+300); err != nil {
		t.Fatalf("the other player's freeze is their own: %v", err)
	}
}

func TestChoosingOnlyCountsWhileAnswersAreOpen(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)
	if e.Choosing(0, c.now) {
		t.Fatalf("choosing before the round should be ignored")
	}
	c.until(t, e, "the face-off", func() bool { return phase(e) == PhaseFaceoff })
	if !e.Choosing(0, c.now+10) {
		t.Fatalf("choosing during the face-off should register")
	}
	if got := e.round.ChoosingUntil[0]; got != c.now+10+e.tm.ChoosingTTL {
		t.Fatalf("the signal lasts %d ms, want %d", got-(c.now+10), e.tm.ChoosingTTL)
	}
	mustPick(t, e, 0, wallet, c.now+20)
	if e.round.ChoosingUntil[0] != 0 {
		t.Fatalf("locking should clear the signal")
	}

	// In the reply window only the player with the reply is choosing anything.
	replyWindow(t, e, c)
	if e.Choosing(0, c.now) {
		t.Fatalf("the player whose answer is held has nothing to choose")
	}
	if !e.Choosing(1, c.now) {
		t.Fatalf("the player with the reply should be able to signal")
	}
}

// -------------------------------------------------------------- records

func TestEverySubmissionAndRoundIsRecorded(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 0, wallet, c.now+500) // held
	replyWindow(t, e, c)
	mustPick(t, e, 1, keys, c.now+500) // beats it
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })

	var subs, closed, started int
	for _, r := range e.DrainRecords() {
		switch r.Kind {
		case RecMatchStarted:
			started++
		case RecSubmission:
			subs++
			if r.Seat == 1 && (!r.Correct || !r.IsSteal || r.AnswerID != "a1" || r.Raw != "Keys" || r.Normalized != "keys") {
				t.Fatalf("the reply should be recorded as a scoring steal on a1: %+v", r)
			}
			if r.Seat == 0 && (r.Correct || r.IsSteal || r.AnswerID != "a3" || r.Raw != "Wallet") {
				t.Fatalf("the beaten answer should be recorded on a3, not scoring: %+v", r)
			}
		case RecRoundClosed:
			closed++
			if r.Winner != 1 || r.Points != 30 || !r.Stolen || r.Scores != [2]int{0, 30} {
				t.Fatalf("round record = %+v", r)
			}
		}
	}
	if started != 1 || subs != 2 || closed != 1 {
		t.Fatalf("records: started=%d subs=%d closed=%d, want 1/2/1", started, subs, closed)
	}
	if again := e.DrainRecords(); len(again) != 0 {
		t.Fatalf("records must be handed over once, got %d more", len(again))
	}
}

func TestAHeldAnswerThatStandsIsRecordedAsScoring(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 0, phoneSlot, c.now+500)
	replyWindow(t, e, c)
	mustPick(t, e, 1, lights, c.now+500) // falls short
	c.until(t, e, "the round to close", func() bool { return e.screen == ScreenRoundResult })

	seen := 0
	for _, r := range e.DrainRecords() {
		if r.Kind != RecSubmission {
			continue
		}
		seen++
		if r.Seat == 0 && (!r.Correct || r.IsSteal || r.AnswerID != "a2") {
			t.Fatalf("the answer that held should be recorded as scoring on a2: %+v", r)
		}
		if r.Seat == 1 && (r.Correct || !r.IsSteal || r.AnswerID != "a5") {
			t.Fatalf("the reply that fell short should be recorded on a5, not scoring: %+v", r)
		}
	}
	if seen != 2 {
		t.Fatalf("submissions recorded = %d, want 2", seen)
	}
}

func TestRematchNeedsBothPlayers(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)
	e.finishGame(0, c.now)
	ready, err := e.Rematch(0)
	if err != nil || ready {
		t.Fatalf("one player asking is not enough: ready=%v err=%v", ready, err)
	}
	ready, _ = e.Rematch(1)
	if !ready {
		t.Fatalf("both asked, so it should be ready")
	}
	e.Restart(testDeck(), c.now)
	if e.Screen() != ScreenIntro || e.Scores() != [2]int{0, 0} || len(e.history) != 0 {
		t.Fatalf("a rematch should start clean: screen=%s scores=%v", e.Screen(), e.Scores())
	}
}
