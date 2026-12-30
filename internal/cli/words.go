package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/MrCruello/geodice/internal/app"
	"golang.org/x/term"
)

const listed = 40 // the most words shown at once

// AskWords reads six words from a terminal in raw mode. Tab completes a word.
func AskWords(terminal io.ReadWriter, width, height int) (string, error) {
	fmt.Fprint(terminal, "Type the six words. Tab completes a word.\r\n")
	t := term.NewTerminal(terminal, "> ")
	if width > 0 && height > 0 {
		t.SetSize(width, height)
	}
	t.AutoCompleteCallback = func(line string, pos int, key rune) (string, int, bool) {
		if key != '\t' {
			return "", 0, false
		}
		newLine, newPos, list := complete(line, pos)
		if list != "" {
			fmt.Fprintln(t, list)
		}
		return newLine, newPos, true
	}
	for {
		line, err := t.ReadLine()
		if errors.Is(err, io.EOF) {
			fmt.Fprint(terminal, "\r\n")
			return "", errors.New("cancelled")
		}
		if err != nil && !errors.Is(err, term.ErrPasteIndicator) {
			return "", err
		}
		if strings.TrimSpace(line) != "" {
			return line, nil
		}
	}
}

// complete finishes the word at pos, or as much of it as is certain. If there
// is a choice left, it also returns the words to choose from.
func complete(line string, pos int) (newLine string, newPos int, list string) {
	r := app.Suggest(line, pos, listed+1)
	if len(r.Words) == 0 {
		return line, pos, ""
	}
	if len(r.Words) == 1 {
		w := r.Words[0]
		rest := line[r.End:]
		if rest == "" && r.Position < 6 {
			w += " "
		}
		return line[:r.Start] + w + rest, r.Start + len(w), ""
	}
	if r.Typing {
		common := r.Words[0]
		for _, w := range r.Words {
			for !strings.HasPrefix(w, common) {
				common = common[:len(common)-1]
			}
		}
		// With more matches than were asked for, this may be too long.
		if len(r.Words) <= listed && len(common) > pos-r.Start {
			return line[:r.Start] + common + line[r.End:], r.Start + len(common), ""
		}
	}
	words, more := r.Words, ""
	if len(words) > listed {
		words, more = words[:listed], " …"
	}
	prefix := ""
	if !r.Typing {
		prefix = "Similar: "
	}
	return line, pos, prefix + strings.Join(words, "  ") + more
}
