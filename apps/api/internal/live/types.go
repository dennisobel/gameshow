// Package live runs a match between two players.
//
// The match is decided here, on the server, and nowhere else. A browser sends
// what its player did (pressed start, chose an answer, locked it) and receives
// the state of the show to draw. It never runs a clock, never judges an answer
// and never learns where a choice sits on the board before it is turned over.
// That is what makes "whoever answers first, answers first" true: there is
// exactly one clock, and it is not on either player's phone.
//
// A round, in short. Each player is shown the board's own answers as buttons, in
// a shuffled order and without their points. The first to lock one sets the bar.
// If it is the top answer the round is theirs. If it is not, it is held on the
// board and the other player gets one reply: a higher answer steals the round,
// anything else leaves it with the player who was first.
//
// The Engine in this package is a pure state machine. It does no I/O, starts no
// goroutines and reads no wall clock; every call is handed the time. That keeps
// the rules testable with a fake clock, including awkward cases like two
// answers arriving a few milliseconds apart.
package live

import (
	"errors"
	"math/rand/v2"
	"sort"
	"strings"
)

// Phase is a step within a round.
type Phase string

const (
	PhaseQuestion    Phase = "question"    // the host reads the question
	PhaseCountdown   Phase = "countdown"   // 3, 2, 1, go
	PhaseFaceoff     Phase = "faceoff"     // both players race to lock an answer
	PhaseReveal      Phase = "reveal"      // a locked answer is on stage, about to be turned over
	PhaseCorrect     Phase = "correct"     // the answer on stage takes the round
	PhaseHeld        Phase = "held"        // the first answer is on the board, but it is not the top one
	PhaseSteal       Phase = "steal"       // the other player gets one reply to beat it
	PhaseWrong       Phase = "wrong"       // the reply did not beat it
	PhaseLate        Phase = "late"        // the slower answer, shown after the round was decided
	PhaseTimeUp      Phase = "timeUp"      // nobody answered in time
	PhaseBoardReveal Phase = "boardReveal" // the remaining answers flip
	PhaseDone        Phase = "done"
)

// Screen is what both players are looking at. Server-driven: the two phones
// change screen together because the server changes it for both.
type Screen string

const (
	ScreenLobby       Screen = "lobby"
	ScreenIntro       Screen = "intro"
	ScreenRound       Screen = "round"
	ScreenRoundResult Screen = "roundResult"
	ScreenScoreboard  Screen = "scoreboard"
	ScreenFinalIntro  Screen = "finalIntro"
	ScreenSuddenIntro Screen = "suddenIntro"
	ScreenResult      Screen = "result"
)

// Round kinds, as the spin names them plus the tie-breaker.
const (
	KindNormal = "normal"
	KindDouble = "double"
	KindFinal  = "final"
	KindSudden = "sudden"
)

// Answer is one board slot. Its text is offered as a choice once answers open;
// where it sits on the board stays secret until it is turned over.
type Answer struct {
	ID         string
	Rank       int
	Text       string
	Points     int // base points; the round's multiplier is applied on scoring
	PanelCount int
}

// Round is one question with its board. Answers are kept best first: slot 0 is
// the top answer, and a lower slot number always beats a higher one.
type Round struct {
	QuestionID string
	Prompt     string
	Kind       string
	Multiplier int
	Seconds    int
	Answers    []Answer
}

// Deck is everything a match will ask: the regular rounds, then tie-breakers
// that are only used if the scores are level.
type Deck struct {
	Rounds []Round
	Sudden []Round
}

func (d *Deck) prepare() {
	for _, list := range []*[]Round{&d.Rounds, &d.Sudden} {
		for i := range *list {
			r := &(*list)[i]
			if r.Multiplier < 1 {
				r.Multiplier = 1
			}
			if r.Seconds < 1 {
				r.Seconds = 15
			}
			// "Higher on the board" is decided by slot number, so the order is
			// made certain here instead of trusted from whoever built the deck.
			sort.SliceStable(r.Answers, func(a, b int) bool { return r.Answers[a].Rank < r.Answers[b].Rank })
		}
	}
}

// PlayerInfo is what a seat brings to the table.
type PlayerInfo struct {
	Name   string `json:"name"`
	Avatar int    `json:"avatar"`
}

type Player struct {
	PlayerInfo
	Score      int
	Streak     int
	FreezeUsed bool
}

type TileKind string

const (
	TileHidden TileKind = "hidden"
	TileHeld   TileKind = "held"   // the first answer, face up and waiting to see if it is beaten
	TileWon    TileKind = "won"    // took the round
	TileStolen TileKind = "stolen" // took the round by beating the held answer
	TileBeaten TileKind = "beaten" // was held, then beaten
	TileShort  TileKind = "short"  // the reply that did not beat the held answer
	TileLate   TileKind = "late"   // chosen after the top answer had already been taken
	TileBoard  TileKind = "board"  // nobody chose it; turned over when the round closed
)

type Tile struct {
	Kind   TileKind
	By     int // seat, or -1
	Points int // already multiplied
}

// Sub is one locked answer.
type Sub struct {
	Seat int
	// Option is the button that was pressed: a position in RoundState.Options.
	Option int
	// Tile is the board slot behind that button.
	Tile     int
	At       int64 // ms after the answer window opened
	Steal    bool  // this is the reply to a held answer
	Revealed bool  // the other player may see which button it was
	Recorded bool
}

// RoundState is a round in progress.
type RoundState struct {
	Def        *Round
	Number     int
	Phase      Phase
	PhaseStart int64
	NextAt     int64 // 0 = nothing scheduled
	StartedAt  int64
	Deadline   int64 // 0 = no clock
	Duration   int64
	FrozenAt   int64 // 0 = the clock is running
	// Options is the order the choices are shown in: Options[i] is the board
	// slot behind the i-th button. Shuffled for every round, so the position of
	// a button says nothing about what it is worth.
	Options []int
	Subs    []*Sub
	// Queued is an answer that reached the server while the first one was being
	// turned over. It is never first; it is used as the reply, or shown as late.
	Queued  *Sub
	Current *Sub // the answer on stage
	// Held is the first answer once it is on the board without being the top
	// one. It takes the round unless the reply beats it.
	Held          *Sub
	IsSteal       bool // the answer on stage is the reply to the held one
	StealBy       int  // the seat with the reply, or -1
	StealOpen     bool
	Stolen        bool // the reply won
	Tiles         []Tile
	Struck        []int // seats whose reply fell short
	Winner        int   // seat, or -1
	Awarded       int
	StreakBonus   bool
	ChoosingUntil [2]int64
	ChoosingFrom  [2]int64

	bot [2]*botPlan
}

// text is what a locked answer says.
func (r *RoundState) text(s *Sub) string { return r.Def.Answers[s.Tile].Text }

// taken reports whether somebody has already locked a board slot, whether or
// not it has been turned over yet.
func (r *RoundState) taken(tile int) bool {
	for _, s := range r.Subs {
		if s.Tile == tile {
			return true
		}
	}
	return false
}

// pick turns a pressed button into its board slot. An answer can be locked once.
func (r *RoundState) pick(option int) (int, error) {
	if option < 0 || option >= len(r.Options) {
		return 0, ErrBadChoice
	}
	tile := r.Options[option]
	if r.taken(tile) {
		return 0, ErrTaken
	}
	return tile, nil
}

func (r *RoundState) hasSub(seat int) bool {
	for _, s := range r.Subs {
		if s.Seat == seat {
			return true
		}
	}
	return false
}

func (r *RoundState) struck(seat int) bool {
	for _, s := range r.Struck {
		if s == seat {
			return true
		}
	}
	return false
}

// answerOpen reports whether a player may lock an answer right now.
func (r *RoundState) answerOpen() bool {
	return r.FrozenAt == 0 && (r.Phase == PhaseFaceoff || (r.Phase == PhaseSteal && r.StealOpen))
}

// Record is something worth keeping once it has happened. The engine collects
// them; the room writes them to the database off the hot path, so a slow
// query can never delay a round.
type RecordKind int

const (
	RecMatchStarted RecordKind = iota
	RecSubmission
	RecRoundClosed
	RecMatchFinished
	// RecMatchAbandoned says the room closed while a match was still being played.
	RecMatchAbandoned
)

type Record struct {
	Kind RecordKind

	Round      int
	QuestionID string
	Seat       int
	Raw        string
	Normalized string
	AnswerID   string
	Correct    bool
	IsSteal    bool
	MsElapsed  int

	Winner int // seat, or -1
	Points int
	Stolen bool
	Scores [2]int
}

type HostState struct {
	Event string
	Vars  map[string]any
	Mood  string
	Key   int
}

type Fx struct {
	ID   int
	Kind string // sfx | haptic | audience
	Name string
}

type RoundRecord struct {
	Number int
	Kind   string
	Winner int
	Points int
	Answer string
	Stolen bool
}

type Delta struct {
	Player int
	Points int
	Key    int
}

// Errors a player's action can meet. They are shown to the player, so each one
// reads as a sentence.
var (
	ErrNotAccepting    = errors.New("answers are not open right now")
	ErrAlreadyLocked   = errors.New("you already locked an answer")
	ErrBadChoice       = errors.New("that is not one of the choices")
	ErrTaken           = errors.New("the other player locked that answer first")
	ErrPaused          = errors.New("the game is paused")
	ErrWrongScreen     = errors.New("that is not possible right now")
	ErrNeedBothSeats   = errors.New("waiting for the other player")
	ErrFreezeUsed      = errors.New("you already used your freeze")
	ErrNotYours        = errors.New("it is not your turn to answer")
	ErrBotRoomOnly     = errors.New("only a game against the computer can be paused")
	ErrNothingToDecide = errors.New("there is nothing to decide")
)

func other(seat int) int { return 1 - seat }

var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

func numberWord(n int) string {
	if n >= 0 && n < len(numberWords) {
		return numberWords[n]
	}
	return itoa(n)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// newRNG returns a seeded generator; tests pass a fixed seed.
func newRNG(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed^0x9E3779B97F4A7C15)) }
