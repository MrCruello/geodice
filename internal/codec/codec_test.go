package codec

import (
	"errors"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/MrCruello/geodice/internal/grid"
	"github.com/MrCruello/geodice/internal/wordlist"
)

func sample(r *rand.Rand, protected bool) ([6]int, Payload) {
	p := Payload{Protected: protected, Cell: r.Uint64N(grid.Cells)}
	if protected {
		p.Salt = uint16(r.UintN(1 << 15))
	}
	w, err := Encode(p)
	if err != nil {
		panic(err)
	}
	return w, p
}

func TestFields(t *testing.T) {
	for _, f := range []*field{gf32, gf243} {
		for a := 1; a < f.size; a++ {
			if f.mul[a][f.inv[a]] != 1 || f.add[a][f.neg[a]] != 0 {
				t.Fatalf("GF(%d): %d has no inverse", f.size, a)
			}
			for b := 1; b < f.size; b++ {
				if f.mul[a][b] == 0 || f.mul[a][b] != f.mul[b][a] {
					t.Fatalf("GF(%d) is not a field", f.size)
				}
			}
		}
	}
}

func TestRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	for i := range 200000 {
		w, p := sample(r, i%2 == 0)
		if got, ok := Decode(w); !ok || got != p {
			t.Fatalf("%v -> %v -> %v", p, w, got)
		}
	}
	for _, p := range []Payload{{}, {Cell: grid.Cells - 1}, {Protected: true}, {Protected: true, Salt: 1<<15 - 1, Cell: grid.Cells - 1}} {
		w, _ := Encode(p)
		if got, ok := Decode(w); !ok || got != p {
			t.Fatalf("%v -> %v", p, got)
		}
	}
}

func TestEverySingleWordErrorIsDetected(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	for n := range 20 {
		w, _ := sample(r, n%2 == 0)
		for i := range w {
			for x := range wordlist.Size {
				c := w
				c[i] = x
				if x != w[i] && checkOK(c) {
					t.Fatalf("undetected: %v -> %v", w, c)
				}
			}
		}
	}
}

func TestEverySwapIsDetected(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	for n := range 100000 {
		w, _ := sample(r, n%2 == 0)
		for i := range w {
			for j := i + 1; j < 6; j++ {
				c := w
				c[i], c[j] = c[j], c[i]
				if c != w && checkOK(c) {
					t.Fatalf("undetected: %v -> %v", w, c)
				}
			}
		}
	}
}

func TestRandomWordsAreRejected(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 4))
	const n = 4000000
	accepted, plain := 0, 0
	for range n {
		var w [6]int
		for i := range w {
			w[i] = r.IntN(wordlist.Size)
		}
		if p, ok := Decode(w); ok {
			accepted++
			if !p.Protected {
				plain++
			}
		}
	}
	t.Logf("%d of %d random word sets accepted (1 in %d), %d as unprotected", accepted, n, n/max(accepted, 1), plain)
	if accepted > n/7776*13/10 || plain > 2 {
		t.Error("too many")
	}
}

func problem(t *testing.T, text string) *Problem {
	t.Helper()
	_, _, err := Parse(text)
	var p *Problem
	if !errors.As(err, &p) {
		t.Fatalf("%q: no problem reported (%v)", text, err)
	}
	return p
}

func has(p *Problem, words string) bool {
	for _, s := range p.Suggestions {
		if s.Words == words {
			return true
		}
	}
	return false
}

func TestSuggestions(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	for n := range 300 {
		w, _ := sample(r, n%2 == 0)
		good := Format(w)
		tok := strings.Fields(good)
		i := n % 6

		m := append([]string{}, tok...)
		m[i] = "?"
		if p := problem(t, strings.Join(m, " ")); !has(p, good) {
			t.Fatalf("missing word not recovered: %v", p)
		}
		m[i] = tok[i] + "qq"
		if p := problem(t, strings.Join(m, " ")); !has(p, good) || len(p.Unknown) != 1 || p.Unknown[0].Position != i+1 {
			t.Fatalf("misspelt word not recovered: %v", p)
		}
		c := w
		j := (i + 1) % 6
		c[i], c[j] = c[j], c[i]
		if c != w {
			if p := problem(t, Format(c)); !has(p, good) {
				t.Fatalf("swap not suggested: %v", p)
			}
		}
		if near := wordlist.Near(tok[i], 1); len(near) > 1 {
			c := w
			c[i] = near[1]
			if p := problem(t, Format(c)); !has(p, good) {
				t.Fatalf("similar word not suggested: %v", p)
			}
		}
	}
}

func TestTokens(t *testing.T) {
	for in, want := range map[string]string{
		"  Drop-Down\tYO-YO  zoom":  "drop-down yo-yo zoom",
		"drop down yo yo zoom":      "drop-down yo-yo zoom",
		"abacus-t-shirt-zoom":       "abacus t-shirt zoom",
		"abacus.zoom/felt\u2011tip": "abacus zoom felt-tip",
		"abacus ? zoom":             "abacus ? zoom",
	} {
		if got := strings.Join(Tokens(in), " "); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	// Any separator, for every possible pair with a hyphenated word.
	for i := range wordlist.Size {
		for _, h := range []string{"drop-down", "felt-tip", "t-shirt", "yo-yo"} {
			if got := Tokens(h + "-" + wordlist.Word(i) + "-" + h); len(got) != 3 || got[1] != wordlist.Word(i) {
				t.Fatalf("%s: %v", wordlist.Word(i), got)
			}
		}
	}
	problem(t, "")
	problem(t, "abacus abacus abacus abacus abacus abacus")
	problem(t, "? ? zoom zoom zoom zoom")
}
