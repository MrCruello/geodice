package app

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/MrCruello/geodice/internal/codec"
	"github.com/MrCruello/geodice/internal/wordlist"
)

// SuggestResult holds the words that fit the one being typed.
type SuggestResult struct {
	Words []string `json:"words"`
	// Start and End mark the text that a chosen word replaces.
	Start int `json:"start"`
	End   int `json:"end"`
	// Position is the number of the word being typed, from 1, and Count the
	// number of words in the text.
	Position int `json:"position"`
	Count    int `json:"count"`
	// Typing reports that the letters so far are the start of a listed word.
	Typing bool `json:"typing"`
}

// Suggest predicts the word at the cursor, a byte offset, from its first
// letters. It deliberately does not use the other words: they determine the
// last one, and filling that in would hide any mistake from the self-check.
func Suggest(text string, cursor, limit int) SuggestResult {
	cursor = min(max(cursor, 0), len(text))
	for cursor > 0 && cursor < len(text) && !utf8.RuneStart(text[cursor]) {
		cursor--
	}
	r := SuggestResult{Words: []string{}, Start: cursor, End: cursor, Count: len(codec.Tokens(text))}
	if i := strings.IndexFunc(text[cursor:], codec.IsSeparator); i >= 0 {
		r.End = cursor + i
	} else {
		r.End = len(text)
	}
	r.Start = wordStart(text[:cursor])

	// A hyphen separates words, but is also part of four of them.
	var found []int
	starts := []int{r.Start}
	if h, size := utf8.DecodeLastRuneInString(text[:r.Start]); size > 0 && codec.Normalize(string(h)) == "-" {
		if s := wordStart(text[:r.Start-size]); s < r.Start-size {
			starts = []int{s, r.Start}
		}
	}
	for i, s := range starts {
		prefix := codec.Normalize(text[s:cursor])
		if utf8.RuneCountInString(prefix) < 2 {
			continue
		}
		words, exact := wordlist.Complete(prefix)
		if joined := i == 0 && len(starts) == 2; joined && !exact {
			continue
		}
		if len(words) > 0 {
			found, r.Start, r.Typing = words, s, exact
			break
		}
	}
	r.Position = len(codec.Tokens(text[:r.Start])) + 1

	// No word of the list is the start of another one, so nothing is left to
	// predict once the word is complete.
	if len(found) == 1 && wordlist.Word(found[0]) == codec.Normalize(text[r.Start:r.End]) {
		found, r.Typing = nil, false
	}
	for _, x := range found[:min(limit, len(found))] {
		r.Words = append(r.Words, wordlist.Word(x))
	}
	return r
}

func wordStart(before string) int {
	i := strings.LastIndexFunc(before, codec.IsSeparator)
	if i < 0 {
		return 0
	}
	_, size := utf8.DecodeRuneInString(before[i:])
	return i + size
}

// suggestUTF16 is Suggest with the text positions of JavaScript.
func suggestUTF16(text string, cursor, limit int) SuggestResult {
	at, units := len(text), 0
	for i, c := range text {
		if units >= cursor {
			at = i
			break
		}
		units += utf16.RuneLen(c)
	}
	r := Suggest(text, at, limit)
	r.Start = len(utf16.Encode([]rune(text[:r.Start])))
	r.End = len(utf16.Encode([]rune(text[:r.End])))
	return r
}
