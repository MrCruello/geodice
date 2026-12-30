// Package wordlist provides the EFF large diceware list (7776 words).
package wordlist

import (
	_ "embed"
	"slices"
	"strings"
)

// Size is the number of words: 6^5, one per roll of five dice.
const Size = 7776

//go:embed eff_large.txt
var raw string

var (
	words = strings.Fields(raw)
	index = func() map[string]int {
		m := make(map[string]int, len(words))
		for i, w := range words {
			m[w] = i
		}
		return m
	}()
)

// Word returns the word with index i, 0 <= i < Size.
func Word(i int) string { return words[i] }

// Index returns the index of an exact, lower-case word.
func Index(w string) (int, bool) { i, ok := index[w]; return i, ok }

// Complete returns the indexes of all words that start with prefix, in
// alphabetical order. If there are none, it returns the words whose start is
// one typing mistake away from it, closest first, and exact is false.
func Complete(prefix string) (out []int, exact bool) {
	for i, w := range words {
		if strings.HasPrefix(w, prefix) {
			out = append(out, i)
		}
	}
	n := len([]rune(prefix))
	if len(out) > 0 || n < 4 { // shorter ones resemble too many words
		return out, true
	}
	dist := map[int]int{}
	for i, w := range words {
		for l := n - 1; l <= n+1 && l <= len(w); l++ {
			if Distance(prefix, w[:l]) <= 1 {
				out = append(out, i)
				dist[i] = Distance(prefix, w)
				break
			}
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return dist[a] - dist[b] })
	return out, false
}

// Near returns the indexes of words within maxDist edits of w, closest first.
func Near(w string, maxDist int) []int {
	buckets := make([][]int, maxDist+1)
	for i, c := range words {
		if d := Distance(w, c); d <= maxDist {
			buckets[d] = append(buckets[d], i)
		}
	}
	var out []int
	for _, b := range buckets {
		out = append(out, b...)
	}
	return out
}

// Distance is the edit distance between two words, counting a swap of two
// adjacent letters as a single edit.
func Distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev2 := make([]int, len(rb)+1)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}
