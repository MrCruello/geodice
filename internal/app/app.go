// Package app is the one interface through which the desktop window, the
// command line and the browser use geodice.
package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/MrCruello/geodice/internal/codec"
	"github.com/MrCruello/geodice/internal/coords"
	"github.com/MrCruello/geodice/internal/crypt"
	"github.com/MrCruello/geodice/internal/grid"
	"github.com/MrCruello/geodice/internal/wordlist"
)

// Place is a grid cell as shown to the user.
type Place struct {
	Lat     float64           `json:"lat"`
	Lon     float64           `json:"lon"`
	Bounds  [4]float64        `json:"bounds"` // south, west, north, east
	Formats map[string]string `json:"formats"`
}

// EncodeResult is the result of Encode.
type EncodeResult struct {
	Words     string   `json:"words"`
	Protected bool     `json:"protected"`
	Detected  string   `json:"detected"` // name of the notation that was read
	Warnings  []string `json:"warnings"`
	Place     Place    `json:"place"`
}

// DecodeResult is the result of Decode.
type DecodeResult struct {
	Words     string   `json:"words"`
	Protected bool     `json:"protected"`
	Warnings  []string `json:"warnings"`
	Place     Place    `json:"place"`
}

// CheckResult is the result of Check.
type CheckResult struct {
	OK        bool           `json:"ok"`
	Words     string         `json:"words,omitempty"`
	Protected bool           `json:"protected"`
	Problem   *codec.Problem `json:"problem,omitempty"`
}

// ErrPasswordNeeded is returned by Decode for protected words.
var ErrPasswordNeeded = errors.New("these words are protected; enter the password")

func place(cell uint64) Place {
	c := grid.Decode(cell)
	return Place{c.Lat, c.Lon, [4]float64{c.South, c.West, c.North, c.East}, coords.Render(c.Lat, c.Lon)}
}

// Encode turns a coordinate into six words. An empty password leaves the
// location readable by anyone.
func Encode(input, format, password string) (EncodeResult, error) {
	p, err := coords.Parse(input, format)
	if err != nil {
		return EncodeResult{}, err
	}
	cell := grid.Encode(p.Lat, p.Lon)
	r := EncodeResult{Protected: password != "", Detected: coords.Name(p.Format), Warnings: p.Warnings, Place: place(cell)}
	if r.Warnings == nil {
		r.Warnings = []string{}
	}
	if p.Error > 1 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("This coordinate is only precise to about %s; the words mark the middle of that area.", length(p.Error)))
	}
	pl := codec.Payload{Cell: cell}
	if password != "" {
		pl.Protected = true
		if pl.Salt, err = crypt.NewSalt(); err != nil {
			return EncodeResult{}, err
		}
		if pl.Cell, err = crypt.Encrypt(cell, password, pl.Salt); err != nil {
			return EncodeResult{}, err
		}
	}
	w, err := codec.Encode(pl)
	if err != nil {
		return EncodeResult{}, err
	}
	r.Words = codec.Format(w)

	// Self-check: read the words back before showing them.
	if got, _, err := open(r.Words, password); err != nil || got != cell {
		return EncodeResult{}, errors.New("internal error: the words failed their self-check and were discarded")
	}
	return r, nil
}

func open(words, password string) (cell uint64, protected bool, err error) {
	_, p, err := codec.Parse(words)
	if err != nil || !p.Protected {
		return p.Cell, false, err
	}
	if password == "" {
		return 0, true, ErrPasswordNeeded
	}
	cell, err = crypt.Decrypt(p.Cell, password, p.Salt)
	return cell, true, err
}

// Decode turns six words into a location. If the words contain an error, it
// is returned as a *codec.Problem.
func Decode(words, password string) (DecodeResult, error) {
	cell, protected, err := open(words, password)
	if err != nil {
		return DecodeResult{}, err
	}
	w, _, _ := codec.Parse(words)
	r := DecodeResult{Words: codec.Format(w), Protected: protected, Warnings: []string{}, Place: place(cell)}
	if protected {
		r.Warnings = append(r.Warnings, "geodice cannot tell whether this password is right. A wrong password gives a wrong place that looks just as real.")
	} else if password != "" {
		r.Warnings = append(r.Warnings, "These words are not protected, so the password was not used. Anyone can read this location.")
	}
	return r, nil
}

// Check looks for errors in the words. It never needs the password.
func Check(words string) CheckResult {
	w, p, err := codec.Parse(words)
	if err != nil {
		var pr *codec.Problem
		if !errors.As(err, &pr) {
			pr = &codec.Problem{Message: err.Error()}
		}
		return CheckResult{Problem: pr}
	}
	return CheckResult{OK: true, Words: codec.Format(w), Protected: p.Protected}
}

// Passphrase returns a random password of five EFF words (about 64 bits),
// joined with hyphens so that it is not mistaken for a six-word location.
func Passphrase() (string, error) {
	var w [5]string
	for i := range w {
		n, err := rand.Int(rand.Reader, big.NewInt(wordlist.Size))
		if err != nil {
			return "", err
		}
		w[i] = wordlist.Word(int(n.Int64()))
	}
	return strings.Join(w[:], "-"), nil
}

func length(m float64) string {
	switch {
	case m < 10:
		return fmt.Sprintf("%.1f m", m)
	case m < 1000:
		return fmt.Sprintf("%.0f m", m)
	case m < 10000:
		return fmt.Sprintf("%.1f km", m/1000)
	}
	return fmt.Sprintf("%.0f km", m/1000)
}

// Call runs a method with JSON input and output, for use from JavaScript. The
// output is {"ok": ...} or {"error": {...}}.
func Call(method, input string) (output string) {
	type failure struct {
		Message       string         `json:"message"`
		NeedsPassword bool           `json:"needsPassword,omitempty"`
		Problem       *codec.Problem `json:"problem,omitempty"`
	}
	reply := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			return `{"error":{"message":"internal error"}}`
		}
		return string(b)
	}
	defer func() {
		// A crash would end the browser worker or the desktop window.
		if recover() != nil {
			output = `{"error":{"message":"internal error"}}`
		}
	}()
	var in struct {
		Input, Format, Words, Password string
		Cursor                         int
	}
	if err := json.Unmarshal([]byte(input), &in); err != nil {
		return reply(map[string]failure{"error": {Message: "invalid request"}})
	}
	var v any
	var err error
	switch method {
	case "encode":
		v, err = Encode(in.Input, in.Format, in.Password)
	case "decode":
		v, err = Decode(in.Words, in.Password)
	case "check":
		v = Check(in.Words)
	case "suggest":
		v = suggestUTF16(in.Words, in.Cursor, 6)
	case "passphrase":
		v, err = Passphrase()
	case "formats":
		v = coords.Formats
	default:
		err = errors.New("unknown method")
	}
	if err != nil {
		f := failure{Message: err.Error(), NeedsPassword: errors.Is(err, ErrPasswordNeeded)}
		errors.As(err, &f.Problem)
		return reply(map[string]failure{"error": f})
	}
	return reply(map[string]any{"ok": v})
}
