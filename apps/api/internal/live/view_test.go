package live

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// The browser must never be able to learn what it has not earned. These tests
// look at the exact JSON a phone would receive, because that is what an
// attacker with DevTools open would read.
//
// With the answers offered as buttons, the secret is no longer the words. It is
// where each one sits on the board: a player who could read that would simply
// press the top answer every time.

var boardWords = []string{"Keys", "Phone", "Wallet", "Umbrella", "Lights"}

func asJSON(t *testing.T, v View) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal view: %v", err)
	}
	return string(b)
}

func optionTexts(v View) []string {
	out := make([]string, len(v.Round.Options))
	for i, o := range v.Round.Options {
		out[i] = o.Text
	}
	return out
}

// placed lists the choices a view says belong to a board slot.
func placed(v View) map[string]int {
	out := map[string]int{}
	for _, o := range v.Round.Options {
		if o.Tile != nil {
			out[o.Text] = *o.Tile
		}
	}
	return out
}

func TestNoChoiceIsSentBeforeAnswersOpen(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)
	checked := map[Phase]bool{}
	c.until(t, e, "the face-off", func() bool {
		if e.round != nil && e.round.Phase != PhaseFaceoff {
			checked[e.round.Phase] = true
			for viewer := 0; viewer < 2; viewer++ {
				v := e.View(viewer, c.now)
				if len(v.Round.Options) != 0 {
					t.Fatalf("viewer %d was sent %d choices during %s", viewer, len(v.Round.Options), e.round.Phase)
				}
				body := strings.ToLower(asJSON(t, v))
				for _, w := range boardWords {
					if strings.Contains(body, strings.ToLower(w)) {
						t.Fatalf("viewer %d was sent %q during %s, before answers opened", viewer, w, e.round.Phase)
					}
				}
			}
		}
		return phase(e) == PhaseFaceoff
	})
	if !checked[PhaseQuestion] || !checked[PhaseCountdown] {
		t.Fatalf("the test never saw the question and the countdown: %v", checked)
	}
}

func TestTheChoicesSayNothingAboutWhereTheySit(t *testing.T) {
	e, c := faceoff(t)
	c.now += 1000
	e.Choosing(0, c.now)

	var orders [2]string
	for viewer := 0; viewer < 2; viewer++ {
		v := e.View(viewer, c.now)

		got := optionTexts(v)
		orders[viewer] = strings.Join(got, "|")
		sort.Strings(got)
		want := append([]string(nil), boardWords...)
		sort.Strings(want)
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("viewer %d: choices = %v, want exactly the board's answers", viewer, got)
		}

		if p := placed(v); len(p) != 0 {
			t.Fatalf("viewer %d was told where choices sit before any was turned over: %v", viewer, p)
		}
		for i, a := range v.Round.Def.Question.Answers {
			if a.Text != "" {
				t.Fatalf("viewer %d was sent the text of board slot %d while it was face down", viewer, i+1)
			}
		}
		// The only place a board word may appear is the list of choices.
		body := asJSON(t, v)
		for _, w := range boardWords {
			if n := strings.Count(body, w); n != 1 {
				t.Fatalf("viewer %d: %q appears %d times in the view, want once (as a choice)", viewer, w, n)
			}
		}
	}
	if orders[0] != orders[1] {
		t.Fatalf("the two players were shown the choices in different orders:\n%s\n%s", orders[0], orders[1])
	}
}

// A choice is placed on the board when it is turned over, and not a moment
// before: not while it is on stage, and not for any other choice.
func TestOnlyAnAnswerTurnedOverIsPlacedOnTheBoard(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 0, phoneSlot, c.now+500)

	// On stage: both players see which button it was. Nobody sees its slot.
	for viewer := 0; viewer < 2; viewer++ {
		v := e.View(viewer, c.now+600)
		cur := v.Round.Current
		if cur == nil || cur.Option == nil || v.Round.Options[*cur.Option].Text != "Phone" {
			t.Fatalf("viewer %d should see that Phone is on stage: %+v", viewer, cur)
		}
		if cur.Tile != nil || len(placed(v)) != 0 {
			t.Fatalf("viewer %d was told where the answer sits before it was turned over", viewer)
		}
	}

	c.until(t, e, "the answer to go on the board", func() bool { return phase(e) == PhaseHeld })
	for viewer := 0; viewer < 2; viewer++ {
		v := e.View(viewer, c.now)
		if p := placed(v); len(p) != 1 || p["Phone"] != phoneSlot {
			t.Fatalf("viewer %d: placed = %v; only Phone, in slot 2, should be known", viewer, p)
		}
		shown := map[string]bool{}
		for _, a := range v.Round.Def.Question.Answers {
			if a.Text != "" {
				shown[a.Text] = true
			}
		}
		if len(shown) != 1 || !shown["Phone"] {
			t.Fatalf("viewer %d sees %v on the board; only Phone should be face up", viewer, shown)
		}
		if cur := v.Round.Current; cur == nil || cur.Tile == nil || *cur.Tile != phoneSlot {
			t.Fatalf("viewer %d should now be told the answer's slot: %+v", viewer, cur)
		}
	}

	// The reply window: the player choosing a reply still knows nothing about
	// the four choices left, which is the whole difficulty of it.
	replyWindow(t, e, c)
	if p := placed(e.View(1, c.now)); len(p) != 1 {
		t.Fatalf("the player with the reply was told where other choices sit: %v", p)
	}

	// Once the board is turned over, everything is shown, and not before.
	c.until(t, e, "the board reveal", func() bool { return phase(e) == PhaseBoardReveal })
	v := e.View(1, c.now)
	for i, a := range v.Round.Def.Question.Answers {
		if a.Text == "" {
			t.Fatalf("answer %d still hidden after the board was revealed", i+1)
		}
	}
	if p := placed(v); len(p) != len(boardWords) {
		t.Fatalf("after the board reveal every choice should be placed: %v", p)
	}
}

func TestTheOtherPlayersQueuedAnswerStaysSecretUntilItIsShown(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 0, keys, c.now+500)
	mustPick(t, e, 1, umbrella, c.now+530) // second: queued behind the reveal

	// Seat 0 may see that seat 1 locked in, but not which answer.
	v0 := e.View(0, c.now+600)
	if len(v0.Round.Subs) != 2 {
		t.Fatalf("seat 0 should see that two players have locked, got %d", len(v0.Round.Subs))
	}
	for _, s := range v0.Round.Subs {
		if s.Player == 1 && s.Option != nil {
			t.Fatalf("seat 0 was sent seat 1's choice before it was shown")
		}
		if s.Player == 1 && s.Tile != nil {
			t.Fatalf("seat 0 was told which board slot seat 1 chose")
		}
	}
	// Seat 1 sees their own choice, and not yet where it sits.
	v1 := e.View(1, c.now+600)
	var own SubView
	for _, s := range v1.Round.Subs {
		if s.Player == 0 { // seat 1 is player 0 in their own picture
			own = s
		}
	}
	if own.Option == nil || v1.Round.Options[*own.Option].Text != "Umbrella" {
		t.Fatalf("a player should always see their own locked answer, got %+v", own)
	}
	if own.Tile != nil {
		t.Fatalf("a player is not told where their own answer sits until it is turned over")
	}

	// After the winner is decided, the slower answer is shown to both.
	c.until(t, e, "the late answer", func() bool { return phase(e) == PhaseLate })
	for viewer := 0; viewer < 2; viewer++ {
		v := e.View(viewer, c.now)
		cur := v.Round.Current
		if cur == nil || cur.Option == nil || v.Round.Options[*cur.Option].Text != "Umbrella" {
			t.Fatalf("viewer %d should now see the slower answer: %+v", viewer, cur)
		}
		if cur.Tile == nil || *cur.Tile != umbrella {
			t.Fatalf("viewer %d should now see where the slower answer sits: %+v", viewer, cur)
		}
	}
}

// The clock is one clock. When the first answer lands it stops on both screens at
// the same instant, which is what makes the race feel fair from either city.
func TestTheFirstLockFreezesTheClockOnBothScreens(t *testing.T) {
	e, c := faceoff(t)
	c.now += 3210
	mustPick(t, e, 1, keys, c.now)
	for viewer := 0; viewer < 2; viewer++ {
		v := e.View(viewer, c.now+500)
		if v.Round.FrozenAt == nil || *v.Round.FrozenAt != c.now {
			t.Fatalf("viewer %d: the clock should read frozen at the moment of the lock (%d), got %v", viewer, c.now, v.Round.FrozenAt)
		}
	}
}

func TestEachPlayerSeesThemselvesOnTheLeft(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 1, keys, c.now+400) // Mombasa, seat 1
	c.until(t, e, "the round to be won", func() bool { return phase(e) == PhaseCorrect })

	mombasa := e.View(1, c.now)
	nairobi := e.View(0, c.now)

	if mombasa.Players[0].Name != "Mombasa" || mombasa.Players[1].Name != "Nairobi" {
		t.Fatalf("seat 1's picture should put them first: %v / %v", mombasa.Players[0].Name, mombasa.Players[1].Name)
	}
	if nairobi.Players[0].Name != "Nairobi" {
		t.Fatalf("seat 0's picture should put them first")
	}
	if w := mombasa.Round.Winner; w == nil || *w != 0 {
		t.Fatalf("Mombasa won, so in their own picture the winner is player 0, got %v", w)
	}
	if w := nairobi.Round.Winner; w == nil || *w != 1 {
		t.Fatalf("in Nairobi's picture the winner is player 1, got %v", w)
	}
	if mombasa.Players[0].Score != 30 || nairobi.Players[1].Score != 30 {
		t.Fatalf("scores must follow the player, not the position")
	}
	if tile := mombasa.Round.Tiles[0]; tile.By == nil || *tile.By != 0 {
		t.Fatalf("the claimed tile should belong to player 0 in Mombasa's picture")
	}
	if tile := nairobi.Round.Tiles[0]; tile.By == nil || *tile.By != 1 {
		t.Fatalf("the claimed tile should belong to player 1 in Nairobi's picture")
	}
}

// Whose answer is held, and whose reply it is, must read correctly from both sides.
func TestTheReplyIsAddressedToTheRightPlayer(t *testing.T) {
	e, c := faceoff(t)
	mustPick(t, e, 0, wallet, c.now+400) // Nairobi, seat 0
	replyWindow(t, e, c)

	nairobi := e.View(0, c.now)
	mombasa := e.View(1, c.now)
	if by := nairobi.Round.StealBy; by == nil || *by != 1 {
		t.Fatalf("in Nairobi's picture the reply is the other player's, got %v", by)
	}
	if by := mombasa.Round.StealBy; by == nil || *by != 0 {
		t.Fatalf("in Mombasa's picture the reply is their own, got %v", by)
	}
	if tile := nairobi.Round.Tiles[wallet]; tile.Kind != TileHeld || tile.By == nil || *tile.By != 0 {
		t.Fatalf("Nairobi should see their own answer held: %+v", tile)
	}
	if tile := mombasa.Round.Tiles[wallet]; tile.Kind != TileHeld || tile.By == nil || *tile.By != 1 {
		t.Fatalf("Mombasa should see the other player's answer held: %+v", tile)
	}
	if !nairobi.Round.StealOpen || nairobi.Round.Deadline == nil || nairobi.Round.FrozenAt != nil {
		t.Fatalf("both players should see the reply clock running")
	}
}

func TestTheFinalResultIsAddressedToEachPlayer(t *testing.T) {
	e, c := newMatch(t)
	e.Start(c.now)
	e.players[0].Score, e.players[1].Score = 50, 90
	e.finishGame(1, c.now)

	winner := e.View(1, c.now)
	loser := e.View(0, c.now)
	if winner.Host.Event != "winner" || loser.Host.Event != "loser" {
		t.Fatalf("host lines: winner got %q, loser got %q", winner.Host.Event, loser.Host.Event)
	}
	if o, _ := winner.Outcome.(int); o != 0 {
		t.Fatalf("the winner's own picture should name player 0 as the winner, got %v", winner.Outcome)
	}
	if o, _ := loser.Outcome.(int); o != 1 {
		t.Fatalf("the loser's picture should name player 1 as the winner, got %v", loser.Outcome)
	}
}

func TestTheDeckPreviewDoesNotNameUpcomingQuestions(t *testing.T) {
	e, c := newMatch(t)
	body := asJSON(t, e.View(0, c.now))
	for _, r := range testDeck().Rounds {
		if strings.Contains(body, r.Prompt) {
			t.Fatalf("the lobby view leaked a question prompt: %q", r.Prompt)
		}
		for _, a := range r.Answers {
			if strings.Contains(body, a.Text) {
				t.Fatalf("the lobby view leaked an answer: %q", a.Text)
			}
		}
	}
}
