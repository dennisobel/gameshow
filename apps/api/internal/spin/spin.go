// Package spin turns a category and a seed into a playable round list.
//
// A spin must be deterministic: the same seed over the same pool always yields
// the same questions in the same order. That is what makes a share code
// meaningful — whoever opens the link plays the game that was spun, not a
// similar one.
package spin

import (
	"crypto/rand"
	"encoding/binary"
	mrand "math/rand/v2"
	"slices"
	"time"
)

// Kind labels a round so the client can dress it: double points, the final, or
// an ordinary round.
type Kind string

const (
	Normal Kind = "normal"
	Double Kind = "double"
	Final  Kind = "final"
)

type Round struct {
	Round      int    `json:"round"`
	QuestionID string `json:"questionId"`
	Kind       Kind   `json:"kind"`
	Multiplier int    `json:"multiplier"`
	Seconds    int    `json:"seconds"`
}

var difficultyRank = map[string]int{"easy": 0, "medium": 1, "hard": 2, "insane": 3}

// NewSeed returns a cryptographically random seed for a fresh spin.
func NewSeed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// math/rand's global source is seeded randomly in Go 1.20+, so this
		// fallback is still unpredictable enough for picking questions.
		return int64(mrand.Uint64())
	}
	return int64(binary.LittleEndian.Uint64(b[:]) >> 1) // keep it positive
}

// Plan selects `rounds` questions from the pool and arranges them into a show.
//
// ids and difficulties are parallel slices in a stable order (the caller sorts
// by id). The selection is a partial Fisher-Yates shuffle driven by the seed,
// then the chosen questions are ordered easiest-first so the game ramps and the
// final round lands on the hardest question in the set.
func Plan(ids, difficulties []string, rounds int, seed int64) []Round {
	if len(ids) == 0 || rounds <= 0 {
		return nil
	}
	if rounds > len(ids) {
		rounds = len(ids)
	}

	idx := make([]int, len(ids))
	for i := range idx {
		idx[i] = i
	}

	// ChaCha8 with an explicit seed: reproducible across processes and
	// architectures, unlike a hash-order or map-iteration based shuffle.
	var key [32]byte
	binary.LittleEndian.PutUint64(key[:8], uint64(seed))
	binary.LittleEndian.PutUint64(key[8:16], uint64(seed)*0x9E3779B97F4A7C15)
	rng := mrand.New(mrand.NewChaCha8(key))

	for i := 0; i < rounds; i++ {
		j := i + rng.IntN(len(idx)-i)
		idx[i], idx[j] = idx[j], idx[i]
	}
	chosen := idx[:rounds]

	// Easiest first. Ties keep shuffle order, so two spins that pick the same
	// questions in a different order still differ.
	for i := 1; i < len(chosen); i++ {
		for j := i; j > 0; j-- {
			a, b := chosen[j-1], chosen[j]
			if difficultyRank[difficulties[a]] <= difficultyRank[difficulties[b]] {
				break
			}
			chosen[j-1], chosen[j] = chosen[j], chosen[j-1]
		}
	}

	out := make([]Round, rounds)
	for i, c := range chosen {
		r := Round{Round: i + 1, QuestionID: ids[c], Kind: Normal, Multiplier: 1, Seconds: 15}
		switch {
		case i == rounds-1 && rounds > 1:
			// The final round is worth triple and is the climax of the show.
			r.Kind, r.Multiplier = Final, 3
		case rounds >= 4 && i == rounds-3:
			// One double-points round, placed so it lifts the middle of the game.
			r.Kind, r.Multiplier = Double, 2
		}
		out[i] = r
	}
	return out
}

// Candidate is a question a game could ask a particular player.
type Candidate struct {
	ID         string
	Difficulty string
	// Local is true for a question written for the player's own region, and false for
	// one written for everyone.
	Local bool
	// Played is when this player last played the question, or the zero time if they
	// never have.
	Played time.Time
}

// LocalRounds is how many rounds of a game are meant to come from the player's own
// region: at least half, so a Kenyan player's game is clearly a Kenyan one, and the
// rest from questions written for everyone. Three of five.
func LocalRounds(rounds int) int { return (rounds + 1) / 2 }

// Choose picks the questions for a game from everything it could ask.
//
// Two rules decide it, and the second works inside the first.
//
// The mix. At least half the rounds come from the player's own region when there are
// that many (LocalRounds), and the rest from questions written for everyone. If the
// region has fewer than that, all of them are used and everyone's fill the game; if
// everyone's questions run out, the region's make up the difference. A category that
// has nothing regional is simply a game of everyone's questions.
//
// The freshness. Within each of those two groups, questions this player has never
// played come first, in a random order; once they have played everything in the
// group, the ones they played longest ago come first. A player who plays often
// therefore meets a repeat only when the bank has nothing newer to offer them.
//
// The choice is a pure function of its inputs and the seed, so a game can be
// reproduced; the caller sorts the inputs (by id), which fixes the order the seed
// shuffles. Plan then arranges what was chosen into a show.
func Choose(cands []Candidate, rounds int, seed int64) []Candidate {
	if rounds <= 0 || len(cands) == 0 {
		return nil
	}
	rounds = min(rounds, len(cands))

	var local, everyone []Candidate
	for _, c := range cands {
		if c.Local {
			local = append(local, c)
		} else {
			everyone = append(everyone, c)
		}
	}

	fromLocal := min(len(local), LocalRounds(rounds))
	fromEveryone := rounds - fromLocal
	if fromEveryone > len(everyone) {
		fromEveryone = len(everyone)
		fromLocal = rounds - fromEveryone // rounds <= len(cands), so there are enough
	}

	// A different salt from Plan's, so the two shuffles of one seed are unrelated.
	var key [32]byte
	binary.LittleEndian.PutUint64(key[:8], uint64(seed))
	binary.LittleEndian.PutUint64(key[8:16], uint64(seed)*0xD6E8FEB86659FD93)
	binary.LittleEndian.PutUint64(key[16:24], 0xC0FFEE)
	rng := mrand.New(mrand.NewChaCha8(key))

	out := make([]Candidate, 0, rounds)
	out = append(out, freshest(local, fromLocal, rng)...)
	out = append(out, freshest(everyone, fromEveryone, rng)...)
	return out
}

// freshest returns n of the pool: shuffled, then stably ordered so that what the
// player has never played comes first and then what they played longest ago.
func freshest(pool []Candidate, n int, rng *mrand.Rand) []Candidate {
	p := slices.Clone(pool)
	rng.Shuffle(len(p), func(i, j int) { p[i], p[j] = p[j], p[i] })
	// The zero time is before every real one, so "never" sorts ahead of "once". The
	// sort is stable, so ties (every unplayed question, say) keep the shuffled order.
	slices.SortStableFunc(p, func(a, b Candidate) int { return a.Played.Compare(b.Played) })
	return p[:n]
}

// shareAlphabet omits 0/O/1/I/L so a code read aloud or typed from a photo is
// unambiguous.
const shareAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// NewShareCode returns a short, URL-safe, unambiguous code.
func NewShareCode(n int) string {
	b := make([]byte, n)
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		for i := range b {
			b[i] = shareAlphabet[mrand.IntN(len(shareAlphabet))]
		}
		return string(b)
	}
	for i, v := range raw {
		b[i] = shareAlphabet[int(v)%len(shareAlphabet)]
	}
	return string(b)
}
