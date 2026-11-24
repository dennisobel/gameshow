package editorial

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// The limits a question has to live within. They come from what the game can
// show and say, not from taste:
//
//   - the host reads the prompt aloud, so it cannot run on;
//   - an answer is a button on a phone and a row on the board, so it has to fit;
//   - a board is five or so rows tall, and the points are people out of 100.
const (
	MinPromptLen = 12
	MaxPromptLen = 140
	// SoftPromptLen is where the AI pipeline's own format gate stops. A longer
	// prompt is allowed but reads slowly aloud, so the editor says so.
	SoftPromptLen = 110

	MaxAnswerLen = 60
	// SoftAnswerLen is where an answer starts to wrap onto a third line of a
	// button and get cut off on the board.
	SoftAnswerLen = 30

	MaxNoteLen = 1000

	MinLiveAnswers = 4
	MaxAnswers     = 8
	MaxPoints      = 100
)

// RegionGlobal is the region of a question that suits players anywhere. Any
// other region is an upper-case two-letter country code: "KE", "NG", "GB".
const RegionGlobal = "global"

var regionPattern = regexp.MustCompile(`^[A-Z]{2}$`)

var (
	// Difficulties, easiest first: a spun game orders its rounds this way, so the
	// hardest question lands in the final round.
	Difficulties = []string{"easy", "medium", "hard", "insane"}
	// Statuses a question can have. Only "approved" is ever played.
	Statuses = []string{"draft", "review", "approved", "retired"}
)

// AnswerInput is one row of a board as an editor writes it. Rank is not part of
// it: the board is ordered by points, so a row's place follows from its number.
type AnswerInput struct {
	Text   string `json:"text"`
	Points int    `json:"points"`
}

// QuestionInput is a question as an editor submits it.
type QuestionInput struct {
	// Category is the category's slug.
	Category   string        `json:"category"`
	Prompt     string        `json:"prompt"`
	Region     string        `json:"region"`
	Difficulty string        `json:"difficulty"`
	Status     string        `json:"status"`
	Note       string        `json:"note"`
	Answers    []AnswerInput `json:"answers"`
	// Revision is the version the editor started from. Updates only: a save is
	// refused if somebody else has saved since.
	Revision int `json:"revision"`
}

// Problem is one thing wrong with a submission, tied to the field it concerns
// so a form can put the message next to the box.
type Problem struct {
	// Field is "prompt", "category", "region", "difficulty", "status", "note",
	// "answers" for the board as a whole, or "answers[2].text" and
	// "answers[2].points" for one row, counted as the editor submitted them.
	Field   string `json:"field"`
	Message string `json:"message"`
}

// NormalizeRegion returns the stored form of a region and whether it is one:
// "global", or a two-letter country code in capitals. Blank means global.
func NormalizeRegion(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, RegionGlobal) {
		return RegionGlobal, true
	}
	s = strings.ToUpper(s)
	return s, regionPattern.MatchString(s)
}

// Validate tidies the question in place and returns everything that stops it
// being saved. A question that is going live is held to more than one that is a
// draft: a draft can be half written, a live one cannot.
func (q *QuestionInput) Validate() []Problem {
	problems := q.Clean()
	if q.Status == "approved" {
		problems = append(problems, q.CheckPublishable()...)
	}
	return problems
}

// Clean tidies the question in place and checks the rules every question obeys,
// draft or not.
func (q *QuestionInput) Clean() []Problem {
	var problems []Problem
	add := func(field, format string, args ...any) {
		problems = append(problems, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
	}

	q.Category = strings.TrimSpace(q.Category)
	if q.Category == "" {
		add("category", "Choose a category.")
	}

	q.Prompt = Tidy(q.Prompt)
	switch n := RuneLen(q.Prompt); {
	case n == 0:
		add("prompt", "Write the question.")
	case n < MinPromptLen:
		add("prompt", "That is too short to be a question players can answer.")
	case n > MaxPromptLen:
		add("prompt", "That is %d characters, and the most a question can be is %d. The host has to read it aloud.", n, MaxPromptLen)
	}

	var validRegion bool
	if q.Region, validRegion = NormalizeRegion(q.Region); !validRegion {
		add("region", "Choose Global or a country.")
	}

	q.Difficulty = strings.ToLower(strings.TrimSpace(q.Difficulty))
	if q.Difficulty == "" {
		q.Difficulty = "medium"
	}
	if !slices.Contains(Difficulties, q.Difficulty) {
		add("difficulty", "Difficulty must be easy, medium, hard or insane.")
	}

	q.Status = strings.ToLower(strings.TrimSpace(q.Status))
	if q.Status == "" {
		q.Status = "draft"
	}
	if !slices.Contains(Statuses, q.Status) {
		add("status", "Status must be draft, review, approved or retired.")
	}

	q.Note = strings.TrimSpace(strings.ReplaceAll(q.Note, "\r\n", "\n"))
	if n := RuneLen(q.Note); n > MaxNoteLen {
		add("note", "The note is %d characters; the most is %d.", n, MaxNoteLen)
	}

	problems = append(problems, q.cleanAnswers()...)
	return problems
}

func (q *QuestionInput) cleanAnswers() []Problem {
	var problems []Problem
	add := func(field, format string, args ...any) {
		problems = append(problems, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
	}

	kept := make([]AnswerInput, 0, len(q.Answers))
	firstRow := map[string]int{} // normalised text -> the row that used it first
	total := 0

	for i, a := range q.Answers {
		text := Tidy(a.Text)
		// A row the editor never filled in is not a mistake, it is an empty row.
		if text == "" && a.Points == 0 {
			continue
		}
		field := fmt.Sprintf("answers[%d]", i)

		switch n := RuneLen(text); {
		case n == 0:
			add(field+".text", "Write the answer.")
		case n > MaxAnswerLen:
			add(field+".text", "That is %d characters; an answer can be at most %d to fit a button.", n, MaxAnswerLen)
		default:
			key := Normalize(text)
			if key == "" {
				add(field+".text", "Use letters or numbers in the answer.")
			} else if prev, dup := firstRow[key]; dup {
				add(field+".text", "That is the same answer as row %d.", prev+1)
			} else {
				firstRow[key] = i
			}
		}

		if a.Points < 1 || a.Points > MaxPoints {
			add(field+".points", "Points must be a whole number from 1 to %d.", MaxPoints)
		} else {
			total += a.Points
		}
		kept = append(kept, AnswerInput{Text: text, Points: a.Points})
	}

	if len(kept) > MaxAnswers {
		add("answers", "A board holds at most %d answers; this has %d.", MaxAnswers, len(kept))
	}
	if total > MaxPoints {
		add("answers", "The points add up to %d. They are people out of %d, so they cannot add up to more than %d.", total, MaxPoints, MaxPoints)
	}

	// The board runs from the answer most people gave to the one fewest did. A
	// stable sort means two answers on equal points stay in the order the editor
	// wrote them, which is how an editor decides which of a tie sits higher.
	sort.SliceStable(kept, func(a, b int) bool { return kept[a].Points > kept[b].Points })
	q.Answers = kept
	return problems
}

// CheckPublishable returns what stops a question being played. It assumes Clean
// has already run.
func (q *QuestionInput) CheckPublishable() []Problem {
	if len(q.Answers) < MinLiveAnswers {
		return []Problem{{
			Field: "answers",
			Message: fmt.Sprintf("A live question needs at least %d answers; this has %d.",
				MinLiveAnswers, len(q.Answers)),
		}}
	}
	return nil
}

// Points returns what the answers add up to.
func Points(answers []AnswerInput) int {
	n := 0
	for _, a := range answers {
		n += a.Points
	}
	return n
}

// Share is the fraction of the 100 people surveyed who gave an answer worth this
// many points.
func Share(points int) float64 { return float64(points) / 100.0 }

// SameBoard reports whether two boards are the same words on the same points in
// the same order. A save that changes only the wording of the question leaves
// the board, and everything recorded against it, alone.
func SameBoard(a, b []AnswerInput) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Points != b[i].Points || a[i].Text != b[i].Text {
			return false
		}
	}
	return true
}

// Ties lists the pairs of neighbouring answers that are worth the same. They are
// allowed, and the one higher on the board wins a tie, which is not obvious to a
// player who sees two equal scores. Editors are told; nothing is refused.
func Ties(answers []AnswerInput) [][2]int {
	var out [][2]int
	for i := 1; i < len(answers); i++ {
		if answers[i].Points == answers[i-1].Points {
			out = append(out, [2]int{i - 1, i})
		}
	}
	return out
}
