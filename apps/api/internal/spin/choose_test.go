package spin

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// A pool of candidates: `local` written for the player's region, `everyone` for everyone,
// none of them played yet unless the caller says so.
func candidates(local, everyone int) []Candidate {
	var out []Candidate
	for i := 0; i < local; i++ {
		out = append(out, Candidate{ID: fmt.Sprintf("local%02d", i), Difficulty: "easy", Local: true})
	}
	for i := 0; i < everyone; i++ {
		out = append(out, Candidate{ID: fmt.Sprintf("all%02d", i), Difficulty: "medium"})
	}
	return out
}

func count(cs []Candidate, local bool) int {
	n := 0
	for _, c := range cs {
		if c.Local == local {
			n++
		}
	}
	return n
}

func ids(cs []Candidate) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.ID
	}
	slices.Sort(out)
	return out
}

var epoch = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return epoch.AddDate(0, 0, -n) }

func TestLocalRounds(t *testing.T) {
	// At least half, rounded up.
	for rounds, want := range map[int]int{1: 1, 2: 1, 3: 2, 4: 2, 5: 3, 6: 3, 7: 4, 10: 5} {
		if got := LocalRounds(rounds); got != want {
			t.Errorf("LocalRounds(%d) = %d, want %d", rounds, got, want)
		}
	}
}

func TestAGameIsMostlyLocalWhenThereAreEnough(t *testing.T) {
	for seed := int64(0); seed < 200; seed++ {
		got := Choose(candidates(8, 8), 5, seed)
		if len(got) != 5 || count(got, true) != 3 || count(got, false) != 2 {
			t.Fatalf("seed %d: %d questions, %d local, %d for everyone; want 5, 3 and 2", seed, len(got), count(got, true), count(got, false))
		}
	}
	for rounds, wantLocal := range map[int]int{1: 1, 2: 1, 4: 2, 6: 3, 10: 5} {
		got := Choose(candidates(20, 20), rounds, 7)
		if count(got, true) != wantLocal || len(got) != rounds {
			t.Errorf("%d rounds: %d local of %d, want %d local", rounds, count(got, true), len(got), wantLocal)
		}
	}
}

func TestAFewLocalQuestionsAreAllUsedAndEveryonesFillTheRest(t *testing.T) {
	for seed := int64(0); seed < 100; seed++ {
		got := Choose(candidates(2, 10), 5, seed)
		if count(got, true) != 2 || count(got, false) != 3 {
			t.Fatalf("seed %d: %d local, %d for everyone; want 2 and 3", seed, count(got, true), count(got, false))
		}
	}
}

func TestWhenEveryonesRunOutTheRegionMakesUpTheDifference(t *testing.T) {
	got := Choose(candidates(10, 1), 5, 3)
	if count(got, false) != 1 || count(got, true) != 4 {
		t.Errorf("%d local, %d for everyone; want 4 and 1", count(got, true), count(got, false))
	}
	got = Choose(candidates(6, 0), 5, 3)
	if len(got) != 5 || count(got, true) != 5 {
		t.Errorf("only regional questions: %d chosen, %d local; want 5 and 5", len(got), count(got, true))
	}
}

func TestNothingRegionalIsAGameOfEveryonesQuestions(t *testing.T) {
	got := Choose(candidates(0, 9), 5, 1)
	if len(got) != 5 || count(got, false) != 5 {
		t.Errorf("%d chosen, %d for everyone; want 5 and 5", len(got), count(got, false))
	}
}

func TestNeverMoreThanTheBankHas(t *testing.T) {
	if got := Choose(candidates(1, 2), 5, 1); len(got) != 3 {
		t.Errorf("%d chosen from 3", len(got))
	}
	if Choose(nil, 5, 1) != nil || Choose(candidates(3, 3), 0, 1) != nil {
		t.Error("nothing to choose from, or nothing to choose, should give nothing")
	}
}

// The rule that fixes repeats: what a player has never played comes before anything
// they have.
func TestWhatAPlayerHasNeverPlayedComesFirst(t *testing.T) {
	pool := candidates(0, 10)
	for i := 0; i < 6; i++ { // q0..q5 played, q6..q9 not
		pool[i].Played = daysAgo(10 - i)
	}
	unplayed := []string{"all06", "all07", "all08", "all09"}
	for seed := int64(0); seed < 200; seed++ {
		got := Choose(pool, 3, seed)
		for _, c := range got {
			if !slices.Contains(unplayed, c.ID) {
				t.Fatalf("seed %d chose %s, which was played, while unplayed questions remained", seed, c.ID)
			}
		}
		// Five rounds use all four unplayed ones, and then the one played LONGEST ago.
		five := Choose(pool, 5, seed)
		if !slices.Equal(ids(five), []string{"all00", "all06", "all07", "all08", "all09"}) {
			t.Fatalf("seed %d: five rounds = %v; want the four unplayed plus the oldest played (all00)", seed, ids(five))
		}
	}
}

func TestOnceAPlayerHasPlayedEverythingTheOldestComeFirst(t *testing.T) {
	pool := candidates(0, 8)
	// Played on days 1..8 ago, in scrambled order, so position says nothing.
	for i, d := range []int{3, 8, 1, 6, 2, 7, 4, 5} {
		pool[i].Played = daysAgo(d)
	}
	for seed := int64(0); seed < 100; seed++ {
		got := Choose(pool, 5, seed)
		// The five played longest ago: 8, 7, 6, 5, 4 days.
		var want []string
		for i, d := range []int{3, 8, 1, 6, 2, 7, 4, 5} {
			if d >= 4 {
				want = append(want, pool[i].ID)
			}
		}
		slices.Sort(want)
		if !slices.Equal(ids(got), want) {
			t.Fatalf("seed %d: chose %v; want the five played longest ago, %v", seed, ids(got), want)
		}
	}
}

func TestFreshnessAppliesWithinEachGroup(t *testing.T) {
	pool := candidates(8, 12)
	// Local: l00..l03 played, l04..l07 not. Everyone: a00..a09 played, a10 and a11 not.
	for i := range pool {
		c := &pool[i]
		switch c.ID {
		case "local00", "local01", "local02", "local03":
			c.Played = daysAgo(5)
		}
		if !c.Local && c.ID <= "all09" {
			c.Played = daysAgo(3)
		}
	}
	for seed := int64(0); seed < 200; seed++ {
		got := Choose(pool, 5, seed)
		for _, c := range got {
			switch {
			case c.Local && c.ID <= "local03":
				t.Fatalf("seed %d chose %s, a played regional question, while unplayed regional ones remained", seed, c.ID)
			case !c.Local && c.ID <= "all09":
				t.Fatalf("seed %d chose %s, a played question for everyone, while unplayed ones remained", seed, c.ID)
			}
		}
		if count(got, true) != 3 || count(got, false) != 2 {
			t.Fatalf("seed %d: mix %d/%d", seed, count(got, true), count(got, false))
		}
	}
}

// Steering away from what has been played must not make the unplayed ones predictable:
// among them the choice is as random as it ever was.
func TestUnplayedQuestionsAreChosenEvenly(t *testing.T) {
	pool := candidates(0, 10)
	const games = 3000
	hits := map[string]int{}
	for seed := int64(0); seed < games; seed++ {
		for _, c := range Choose(pool, 3, seed) {
			hits[c.ID]++
		}
	}
	// Each of ten is chosen with probability 3/10 per game: 900 expected, sigma 25.
	for _, c := range pool {
		if hits[c.ID] < 775 || hits[c.ID] > 1025 {
			t.Errorf("%s was chosen %d times in %d games; want about 900", c.ID, hits[c.ID], games)
		}
	}
}

func TestChooseIsDeterministicAndVariesBySeed(t *testing.T) {
	pool := candidates(9, 20)
	for i := range pool {
		if i%3 == 0 {
			pool[i].Played = daysAgo(i + 1)
		}
	}
	a, b := Choose(pool, 5, 42), Choose(pool, 5, 42)
	if !slices.Equal(ids(a), ids(b)) {
		t.Fatal("the same seed gave two different games")
	}
	distinct := map[string]bool{}
	for seed := int64(0); seed < 60; seed++ {
		distinct[fmt.Sprint(ids(Choose(pool, 5, seed)))] = true
	}
	if len(distinct) < 40 {
		t.Errorf("only %d distinct games from 60 seeds", len(distinct))
	}
}

// What Choose picks is exactly what Plan then arranges: handing Plan the chosen
// questions must neither lose nor add one.
func TestPlanArrangesWhatWasChosen(t *testing.T) {
	pool := candidates(8, 8)
	for seed := int64(0); seed < 50; seed++ {
		chosen := Choose(pool, 5, seed)
		var idList, diffs []string
		for _, c := range chosen {
			idList = append(idList, c.ID)
			diffs = append(diffs, c.Difficulty)
		}
		var planned []string
		for _, r := range Plan(idList, diffs, 5, seed) {
			planned = append(planned, r.QuestionID)
		}
		slices.Sort(planned)
		if !slices.Equal(planned, ids(chosen)) {
			t.Fatalf("seed %d: Plan arranged %v from %v", seed, planned, ids(chosen))
		}
	}
}

// The rules as properties, on pools of every shape: they say what must be true of a
// choice, rather than how it is made, so they cannot share a mistake with the code.
func TestChooseObeysTheRulesOnAnyPool(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for trial := 0; trial < 3000; trial++ {
		local, everyone, rounds := rng.IntN(14), rng.IntN(14), 1+rng.IntN(8)
		pool := candidates(local, everyone)
		for i := range pool {
			if rng.IntN(3) == 0 {
				pool[i].Played = daysAgo(1 + rng.IntN(60))
			}
		}
		got := Choose(pool, rounds, int64(trial))

		if want := min(rounds, len(pool)); len(got) != want {
			t.Fatalf("trial %d: chose %d, want %d", trial, len(got), want)
		}
		seen := map[string]bool{}
		for _, c := range got {
			if seen[c.ID] {
				t.Fatalf("trial %d: %s chosen twice", trial, c.ID)
			}
			seen[c.ID] = true
		}

		want := LocalRounds(rounds)
		l, e := count(got, true), count(got, false)
		switch {
		case local >= want && everyone >= len(got)-want:
			if l != want {
				t.Fatalf("trial %d (%d local, %d for everyone, %d rounds): %d local, want exactly %d", trial, local, everyone, rounds, l, want)
			}
		case local < want:
			if l != local {
				t.Fatalf("trial %d: only %d regional exist but %d were used", trial, local, l)
			}
		default: // too few for everyone
			if e != everyone {
				t.Fatalf("trial %d: only %d for everyone exist but %d were used", trial, everyone, e)
			}
		}

		// Never skip a question the player has not played to take one they have, within a group.
		for _, group := range []bool{true, false} {
			skipped, took := false, false
			for _, c := range pool {
				if c.Local != group || seen[c.ID] {
					if c.Local == group && seen[c.ID] && !c.Played.IsZero() {
						took = true
					}
					continue
				}
				if c.Played.IsZero() {
					skipped = true
				}
			}
			if skipped && took {
				t.Fatalf("trial %d: a played question was taken while an unplayed one in the same group was left", trial)
			}
		}
	}
}
