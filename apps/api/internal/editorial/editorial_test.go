package editorial

import (
	"strings"
	"testing"
)

// prompt_norm is a uniqueness key for rows that already exist. If Normalize ever
// changes its output for a string it has handled before, the seed loader and the
// duplicate check stop recognising stored questions. These are the cases that
// pin it.
func TestNormalizeKeepsStoredKeysStable(t *testing.T) {
	cases := map[string]string{
		"Name something people forget when they leave the house.": "name something people forget when they leave the house",
		"Name something people DON'T tell their boss!":            "name something people dont tell their boss",
		"  Name   a   place\tto eat?? ":                           "name a place to eat",
		"Name a 5-star hotel's perk.":                             "name a 5 star hotels perk",
		"Café au lait":                                            "café au lait",
		"":                                                        "",
		"!!!":                                                     "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

// A curly apostrophe is what Word, Google Docs and every phone keyboard type. If
// it reached Normalize unchanged it would split "don't" into "don" and "t" and
// the same question typed two ways would not look like a duplicate.
func TestTidyMakesPastedTextMatchTypedText(t *testing.T) {
	pasted := Tidy("Name something people don’t say  out loud\n.")
	typed := Tidy("Name something people don't say out loud .")
	if pasted != typed {
		t.Fatalf("pasted %q != typed %q", pasted, typed)
	}
	if Normalize(pasted) != Normalize(typed) {
		t.Fatalf("normalised forms differ: %q vs %q", Normalize(pasted), Normalize(typed))
	}
	if strings.ContainsAny(pasted, "’ \n") {
		t.Fatalf("typographic characters survived: %q", pasted)
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Food & Drink":      "food-drink",
		"Everyday Life":     "everyday-life",
		"Kenya's best":      "kenyas-best",
		"  Movies   &  TV ": "movies-tv",
		"90s Kids!":         "90s-kids",
		"музыка":            "", // nothing ASCII to keep: the caller supplies a fallback
		"---":               "",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func valid() QuestionInput {
	return QuestionInput{
		Category:   "food",
		Prompt:     "Name something you would eat with ugali.",
		Region:     "KE",
		Difficulty: "easy",
		Status:     "approved",
		Answers: []AnswerInput{
			{Text: "Sukuma wiki", Points: 38},
			{Text: "Nyama choma", Points: 22},
			{Text: "Beans", Points: 14},
			{Text: "Fish", Points: 9},
			{Text: "Cabbage", Points: 6},
		},
	}
}

func hasProblem(problems []Problem, field string) bool {
	for _, p := range problems {
		if p.Field == field {
			return true
		}
	}
	return false
}

func TestAValidQuestionPasses(t *testing.T) {
	q := valid()
	if problems := q.Validate(); len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
}

func TestDefaultsFillTheBlanks(t *testing.T) {
	q := QuestionInput{Category: "food", Prompt: "Name something people burn in the kitchen."}
	if problems := q.Validate(); len(problems) != 0 {
		t.Fatalf("a bare draft should be valid, got %v", problems)
	}
	if q.Region != RegionGlobal || q.Difficulty != "medium" || q.Status != "draft" {
		t.Fatalf("defaults wrong: region=%q difficulty=%q status=%q", q.Region, q.Difficulty, q.Status)
	}
}

func TestRegions(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"", "global", true},
		{"global", "global", true},
		{"GLOBAL", "global", true},
		{" ke ", "KE", true},
		{"KE", "KE", true},
		{"Kenya", "", false},
		{"K", "", false},
		{"K3", "", false},
		{"KEN", "", false},
	}
	for _, c := range cases {
		q := valid()
		q.Region = c.in
		problems := q.Validate()
		if c.ok {
			if hasProblem(problems, "region") || q.Region != c.want {
				t.Errorf("region %q: got %q, problems %v; want %q", c.in, q.Region, problems, c.want)
			}
		} else if !hasProblem(problems, "region") {
			t.Errorf("region %q should have been refused", c.in)
		}
	}
}

func TestPromptLimits(t *testing.T) {
	q := valid()
	q.Prompt = "Too short"
	if !hasProblem(q.Validate(), "prompt") {
		t.Error("a very short prompt should be refused")
	}

	q = valid()
	q.Prompt = "Name " + strings.Repeat("something ", 20) + "here."
	if !hasProblem(q.Validate(), "prompt") {
		t.Error("a very long prompt should be refused")
	}

	q = valid()
	q.Prompt = "   "
	if !hasProblem(q.Validate(), "prompt") {
		t.Error("a blank prompt should be refused")
	}

	// Length is counted in characters people see, not bytes.
	q = valid()
	q.Prompt = strings.Repeat("é", MaxPromptLen)
	if hasProblem(q.Validate(), "prompt") {
		t.Errorf("%d accented characters is within the limit but was refused", MaxPromptLen)
	}
}

func TestAnAnswerRowNobodyFilledInIsIgnored(t *testing.T) {
	q := valid()
	q.Answers = append(q.Answers, AnswerInput{}, AnswerInput{Text: "  ", Points: 0})
	if problems := q.Validate(); len(problems) != 0 {
		t.Fatalf("empty rows should be dropped quietly: %v", problems)
	}
	if len(q.Answers) != 5 {
		t.Fatalf("empty rows kept: %d answers", len(q.Answers))
	}
}

func TestAnswerProblemsPointAtTheRow(t *testing.T) {
	q := valid()
	q.Answers[1].Text = ""      // row 1: no words
	q.Answers[2].Points = 0     // row 2: no points
	q.Answers[3].Points = 101   // row 3: too many
	q.Answers[4].Text = "beans" // row 4: the same as row 2 ("Beans")
	problems := q.Validate()
	for _, field := range []string{"answers[1].text", "answers[2].points", "answers[3].points", "answers[4].text"} {
		if !hasProblem(problems, field) {
			t.Errorf("expected a problem on %s, got %v", field, problems)
		}
	}
}

func TestDuplicateAnswersIgnoreCasePunctuationAndSpacing(t *testing.T) {
	q := valid()
	q.Answers = []AnswerInput{
		{Text: "Nyama Choma", Points: 30},
		{Text: "nyama   choma!", Points: 20},
		{Text: "Ugali", Points: 10},
		{Text: "Rice", Points: 5},
	}
	if !hasProblem(q.Validate(), "answers[1].text") {
		t.Error("the same answer written twice should be refused")
	}
}

func TestPointsAreOutOfOneHundred(t *testing.T) {
	q := valid()
	q.Answers = []AnswerInput{{"A one", 50}, {"A two", 30}, {"A three", 20}, {"A four", 1}}
	if !hasProblem(q.Validate(), "answers") {
		t.Error("101 points between four answers is more than 100 people and should be refused")
	}

	q = valid()
	q.Answers = []AnswerInput{{"A one", 50}, {"A two", 30}, {"A three", 10}, {"A four", 10}}
	if hasProblem(q.Validate(), "answers") {
		t.Error("exactly 100 points is allowed")
	}
}

func TestTooManyAnswers(t *testing.T) {
	q := valid()
	q.Answers = nil
	for i := 0; i < 9; i++ {
		q.Answers = append(q.Answers, AnswerInput{Text: "Answer " + string(rune('A'+i)), Points: 10})
	}
	if !hasProblem(q.Validate(), "answers") {
		t.Error("nine answers should be refused")
	}
}

func TestTheBoardIsSortedByPointsAndTiesKeepTheirOrder(t *testing.T) {
	q := valid()
	q.Answers = []AnswerInput{
		{Text: "Low", Points: 5},
		{Text: "First tie", Points: 20},
		{Text: "High", Points: 40},
		{Text: "Second tie", Points: 20},
	}
	if problems := q.Validate(); len(problems) != 0 {
		t.Fatal(problems)
	}
	got := []string{}
	for _, a := range q.Answers {
		got = append(got, a.Text)
	}
	want := []string{"High", "First tie", "Second tie", "Low"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if ties := Ties(q.Answers); len(ties) != 1 || ties[0] != [2]int{1, 2} {
		t.Fatalf("ties = %v", ties)
	}
}

func TestADraftMayBeHalfWrittenButALiveQuestionMayNot(t *testing.T) {
	q := valid()
	q.Status = "draft"
	q.Answers = q.Answers[:2]
	if problems := q.Validate(); len(problems) != 0 {
		t.Fatalf("a draft with two answers should be fine: %v", problems)
	}

	q = valid()
	q.Status = "approved"
	q.Answers = q.Answers[:3]
	if !hasProblem(q.Validate(), "answers") {
		t.Error("a live question with three answers should be refused")
	}

	q = valid()
	q.Status = "review"
	q.Answers = nil
	if problems := q.Validate(); len(problems) != 0 {
		t.Fatalf("a question awaiting review may be empty: %v", problems)
	}
}

func TestUnknownStatusAndDifficultyAreRefused(t *testing.T) {
	q := valid()
	q.Status = "published"
	q.Difficulty = "brutal"
	problems := q.Validate()
	if !hasProblem(problems, "status") || !hasProblem(problems, "difficulty") {
		t.Fatalf("got %v", problems)
	}
}

func TestSameBoard(t *testing.T) {
	a := []AnswerInput{{"One", 30}, {"Two", 20}}
	if !SameBoard(a, []AnswerInput{{"One", 30}, {"Two", 20}}) {
		t.Error("identical boards should match")
	}
	for _, other := range [][]AnswerInput{
		{{"One", 30}},
		{{"One", 30}, {"Two", 21}},
		{{"One", 30}, {"Too", 20}},
		{{"Two", 20}, {"One", 30}},
	} {
		if SameBoard(a, other) {
			t.Errorf("%v should not match %v", other, a)
		}
	}
}
