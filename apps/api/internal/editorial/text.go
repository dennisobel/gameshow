// Package editorial holds the rules a human-written question has to meet before
// it can be stored, and the small text helpers that go with them.
//
// It is deliberately free of I/O: no database, no HTTP. The back office, the
// seed loader and the tests all lean on the same functions, so a prompt means
// the same thing to each of them.
package editorial

import (
	"strings"
	"unicode"
)

// quoteFixer straightens the typographic quotes that word processors insert on
// their own. Without it, a question pasted from a document would not match the
// same question typed on a keyboard.
var quoteFixer = strings.NewReplacer(
	"‘", "'", "’", "'", "‚", "'", "‛", "'",
	"“", `"`, "”", `"`, "„", `"`,
	" ", " ", // a non-breaking space looks like a space and is not one
)

// Tidy cleans text a person typed or pasted: whitespace of every kind (line
// breaks included) becomes a single space, the ends are trimmed, and curly
// quotes become straight ones. A question pasted from a document often arrives
// with a stray newline or a double space; neither is worth rejecting.
func Tidy(s string) string {
	return strings.Join(strings.Fields(quoteFixer.Replace(s)), " ")
}

// Normalize reduces text to the form used to decide whether two questions (or
// two answers) are the same: lower case, letters and digits only, apostrophes
// dropped, everything else a single space.
//
// prompt_norm carries a uniqueness constraint in the database, so two prompts
// that differ only in case or punctuation are one question. This is the
// function the seed loader always used, moved here so the back office cannot
// drift from it. It must keep producing the same output for the same input:
// rows already stored were keyed with it, and the AI service has its own copy
// that agrees with it.
func Normalize(s string) string {
	var b strings.Builder
	prevSpace := true
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevSpace = false
		case r == '\'':
		default:
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// Slugify turns a category name into a URL-safe slug: "Food & Drink" becomes
// "food-drink". It keeps ASCII letters and digits only, so a name written
// entirely in another script yields an empty string and the caller must supply
// a fallback.
func Slugify(name string) string {
	var b strings.Builder
	pendingDash := false
	for _, r := range strings.ToLower(Tidy(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
		case r == '\'':
			// "Kenya's" is "kenyas", not "kenya-s".
		default:
			pendingDash = true
		}
	}
	return b.String()
}

// RuneLen is the length a person would count. Go's len counts bytes, which
// would make "café" five characters long.
func RuneLen(s string) int { return len([]rune(s)) }
