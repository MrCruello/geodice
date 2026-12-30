package codec

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MrCruello/geodice/internal/wordlist"
	"golang.org/x/text/unicode/norm"
)

// Problem explains why a text is not a valid code.
type Problem struct {
	Message string `json:"message"`
	// Unknown lists words that are not in the EFF list.
	Unknown []UnknownWord `json:"unknown,omitempty"`
	// Suggestions are complete codes that pass the check. They are guesses.
	Suggestions []Suggestion `json:"suggestions,omitempty"`
}

// UnknownWord is a word that is not in the list, with similar ones that are.
type UnknownWord struct {
	Position int      `json:"position"` // from 1
	Word     string   `json:"word"`
	Similar  []string `json:"similar"`
}

// Suggestion is a possible correction.
type Suggestion struct {
	Words  string `json:"words"`
	Reason string `json:"reason"`
}

func (p *Problem) Error() string { return p.Message }

// Format joins word indexes into the usual text form.
func Format(w [6]int) string {
	s := make([]string, len(w))
	for i, x := range w {
		s[i] = wordlist.Word(x)
	}
	return strings.Join(s, " ")
}

// Tokens splits text into words. Case and separators do not matter, and "?"
// stands for a missing word.
func Tokens(text string) []string {
	parts := strings.FieldsFunc(Normalize(text), separates)
	// Four words of the list contain a hyphen. Neither half of "drop-down",
	// "felt-tip", "t-shirt" and "yo-yo" is misread by joining them again.
	var out []string
	for i := 0; i < len(parts); i++ {
		if i+1 < len(parts) {
			if j := parts[i] + "-" + parts[i+1]; isWord(j) {
				out = append(out, j)
				i++
				continue
			}
		}
		out = append(out, parts[i])
	}
	return out
}

// Normalize removes differences that do not matter: case, letter variants,
// kinds of hyphen and invisible characters.
func Normalize(text string) string {
	text = strings.ToLower(norm.NFKC.String(text))
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\u200b' || r == '\ufeff' || r == '\u00ad' || r == '\u2060':
			return -1
		case r >= '\u2010' && r <= '\u2015' || r == '\u2212':
			return '-'
		}
		return r
	}, text)
}

func separates(r rune) bool {
	return strings.ContainsRune(" \t\r\n.,;:/|_+\"'()[]<>-", r) || r == '\u00a0'
}

// IsSeparator reports whether a character of the original text ends a word.
func IsSeparator(r rune) bool {
	n := Normalize(string(r))
	return n != "" && strings.TrimFunc(n, separates) == ""
}

func isWord(s string) bool { _, ok := wordlist.Index(s); return ok }

// Parse reads and checks a code. On failure the error is a *Problem.
func Parse(text string) ([6]int, Payload, error) {
	var w [6]int
	fail := func(p *Problem) ([6]int, Payload, error) { return [6]int{}, Payload{}, p }
	tok := Tokens(text)
	if len(tok) != 6 {
		msg := fmt.Sprintf("A code has 6 words, but %d were given.", len(tok))
		if len(tok) == 5 {
			msg += " Put a ? where the missing word belongs to recover it."
		}
		return fail(&Problem{Message: msg})
	}
	var unknown []int
	for i, t := range tok {
		x, ok := wordlist.Index(t)
		if !ok {
			unknown = append(unknown, i)
		}
		w[i] = x
	}
	if len(unknown) > 0 {
		return fail(unknownProblem(w, tok, unknown))
	}
	if p, ok := Decode(w); ok {
		return w, p, nil
	}
	return fail(&Problem{
		Message:     "These words contain an error: at least one word is wrong or out of order.",
		Suggestions: suggest(w),
	})
}

func unknownProblem(w [6]int, tok []string, unknown []int) *Problem {
	p := &Problem{}
	for _, i := range unknown {
		if strings.Trim(tok[i], "?") == "" {
			continue
		}
		u := UnknownWord{Position: i + 1, Word: tok[i], Similar: []string{}}
		for _, x := range wordlist.Near(tok[i], 2) {
			if len(u.Similar) < 5 {
				u.Similar = append(u.Similar, wordlist.Word(x))
			}
		}
		p.Unknown = append(p.Unknown, u)
	}
	switch {
	case len(p.Unknown) == 0 && len(unknown) == 1:
		p.Message = "One word is missing."
	case len(p.Unknown) == 0:
		p.Message = "More than one word is missing. Only one can be recovered."
	case len(p.Unknown) == 1:
		p.Message = fmt.Sprintf("Word %d (%q) is not in the EFF word list.", p.Unknown[0].Position, p.Unknown[0].Word)
	default:
		p.Message = "Some words are not in the EFF word list."
	}
	if len(unknown) == 1 {
		// The five other words leave exactly one possibility.
		i := unknown[0]
		w[i] = missing(w, i)
		if _, ok := Decode(w); ok {
			reason := fmt.Sprintf("word %d recovered from the other five", i+1)
			p.Suggestions = []Suggestion{{Format(w), reason}}
		} else {
			p.Message += " The other five words contain an error too."
		}
	}
	return p
}

// suggest looks for simple mistakes that explain a failed check.
func suggest(w [6]int) []Suggestion {
	out := []Suggestion{}
	type cand struct {
		s    Suggestion
		dist int
	}
	var near []cand
	for i := range w {
		for j := i + 1; j < 6; j++ {
			c := w
			c[i], c[j] = c[j], c[i]
			if _, ok := Decode(c); ok {
				out = append(out, Suggestion{Format(c), fmt.Sprintf("words %d and %d swapped", i+1, j+1)})
			}
		}
		c := w
		c[i] = missing(w, i)
		a, b := wordlist.Word(w[i]), wordlist.Word(c[i])
		if _, ok := Decode(c); ok {
			// Replacing a word always satisfies the check word, so only
			// offer it when the two words can really be confused.
			if d := wordlist.Distance(a, b); d <= 2 {
				near = append(near, cand{Suggestion{Format(c), fmt.Sprintf("word %d: %q instead of %q", i+1, b, a)}, d})
			}
		}
	}
	sort.SliceStable(near, func(i, j int) bool { return near[i].dist < near[j].dist })
	for _, c := range near {
		out = append(out, c.s)
	}
	return out
}
