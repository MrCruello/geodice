package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/MrCruello/geodice/internal/codec"
	"github.com/MrCruello/geodice/internal/wordlist"
)

func TestSuggestEveryWord(t *testing.T) {
	for i := range wordlist.Size {
		w := wordlist.Word(i)
		for n := 2; n < len(w); n++ {
			r := Suggest("zoom "+w[:n], 5+n, wordlist.Size)
			if !slices.Contains(r.Words, w) || !r.Typing || r.Start != 5 || r.End != 5+n || r.Position != 2 {
				t.Fatalf("%q in %q: %+v", w[:n], w, r)
			}
		}
		if r := Suggest(w, len(w), 6); len(r.Words) != 0 || r.Typing {
			t.Fatalf("complete word %q: %+v", w, r)
		}
	}
}

func TestSuggest(t *testing.T) {
	for _, c := range []struct {
		text       string // | is the cursor
		first      string // first suggestion
		start, end int
		position   int
		typing     bool
	}{
		{"|", "", 0, 0, 1, false},
		{"u|", "", 0, 1, 1, false},
		{"unriv|", "unrivaled", 0, 5, 1, true},
		{"UnRiV|", "unrivaled", 0, 5, 1, true},
		{"ｕｎｒｉｖ|", "unrivaled", 0, 5, 1, true},
		{"unrivaled |", "", 10, 10, 2, false},
		{"unrivaled spiri| undercoat", "spirited", 10, 15, 2, true},
		{"unrivaled spiri|zz undercoat", "spirited", 10, 17, 2, true},
		{"unrivaled,spiri|", "spirited", 10, 15, 2, true},
		{"unrivaled-spiri|", "spirited", 10, 15, 2, true},
		{"unrivaled\nspiri|", "spirited", 10, 15, 2, true},
		{"undrc|", "undercut", 0, 5, 1, false},
		{"undrcoat|", "undercoat", 0, 8, 1, false},
		{"xqzkw|", "", 0, 5, 1, false},
		{"yo-|", "yo-yo", 0, 3, 1, true},
		{"yo\u2011y|", "yo-yo", 0, 4, 1, true},
		{"yo-yo|", "", 0, 5, 1, false},
		{"zoom t-s|", "t-shirt", 5, 8, 2, true},
		{"zoom-drop-do|", "drop-down", 5, 12, 2, true},
		{"\U0001F600 é unriv|", "unrivaled", 5, 10, 3, true},
		{"\U0001F600|", "", 0, 2, 1, false},
	} {
		cur := strings.Index(c.text, "|")
		text := strings.Replace(c.text, "|", "", 1)
		units := 0
		for _, r := range text[:cur] {
			units++
			if r > 0xffff {
				units++
			}
		}
		r := suggestUTF16(text, units, 6)
		first := ""
		if len(r.Words) > 0 {
			first = r.Words[0]
		}
		if first != c.first || r.Start != c.start || r.End != c.end || r.Position != c.position || r.Typing != c.typing || len(r.Words) > 6 {
			t.Errorf("%q: %+v", c.text, r)
		}
	}
	for _, cur := range []int{-5, 0, 1, 2, 3, 99} { // any position is safe
		suggestUTF16("\U0001F600a", cur, 6)
		Suggest("\U0001F600a", cur, 6)
	}
}

// The last word follows from the others. Offering only the one that fits
// would make any mistake in them look correct.
func TestSuggestIgnoresTheOtherWords(t *testing.T) {
	right := "unrivaled spirits undercoat energetic flaccid "
	wrong := "unrivaled spirits undercoat energetic zoom "
	a, b := Suggest(right+"pl", len(right)+2, wordlist.Size), Suggest(wrong+"pl", len(wrong)+2, wordlist.Size)
	if !slices.Equal(a.Words, b.Words) || len(a.Words) < 10 {
		t.Error(len(a.Words), len(b.Words))
	}
	valid := 0
	for _, w := range a.Words {
		if _, _, err := codec.Parse(right + w); err == nil {
			valid++
		}
	}
	if valid != 1 {
		t.Error(valid, "suggested words pass the check")
	}
}

func TestCallSuggest(t *testing.T) {
	var out struct{ OK SuggestResult }
	if err := json.Unmarshal([]byte(Call("suggest", `{"words":"zoom under","cursor":10}`)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.OK.Words) != 6 || !strings.HasPrefix(out.OK.Words[0], "under") || out.OK.Start != 5 || out.OK.Count != 2 {
		t.Errorf("%+v", out.OK)
	}
	if got := Call("suggest", `{"words":"","cursor":0}`); !strings.Contains(got, `"words":[]`) {
		t.Error(got)
	}
}

func FuzzSuggest(f *testing.F) {
	f.Add("unrivaled spi", 13)
	f.Add("t-\U0001F600", 3)
	f.Fuzz(func(t *testing.T, text string, cursor int) {
		r := Suggest(text, cursor, 6)
		if r.Start < 0 || r.Start > r.End || r.End > len(text) || r.Position < 1 {
			t.Fatalf("%+v", r)
		}
		suggestUTF16(text, cursor, 6)
	})
}
