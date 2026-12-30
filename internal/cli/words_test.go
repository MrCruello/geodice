package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

type fakeTerminal struct {
	io.Reader
	bytes.Buffer
}

func (f *fakeTerminal) Read(b []byte) (int, error) { return f.Reader.Read(b) }

func ask(keys string) (string, string, error) {
	// One key per read, as when a person types.
	f := &fakeTerminal{Reader: iotestOneByte{strings.NewReader(keys)}}
	line, err := AskWords(f, 80, 24)
	return line, f.String(), err
}

type iotestOneByte struct{ r io.Reader }

func (o iotestOneByte) Read(b []byte) (int, error) { return o.r.Read(b[:1]) }

func TestAskWords(t *testing.T) {
	const want = "unrivaled spirits undercoat energetic flaccid playtime"
	line, _, err := ask("unriv\tspirits undercoa\tenerge\tflacc\tplayti\t\r")
	if err != nil || line != want {
		t.Errorf("%q %v", line, err)
	}
	if _, screen, _ := ask("playt\r"); !strings.Contains(screen, "Tab completes") {
		t.Error(screen)
	}
	// Several matches: finish the common part first, then list them.
	if _, screen, _ := ask("underc\t\r"); !strings.Contains(screen, "undercoat  ") {
		t.Error(screen)
	}
	if line, screen, _ := ask("undrcoa\t\r"); line != "undercoat " && !strings.Contains(screen, "Similar: undercoat") {
		t.Errorf("%q %q", line, screen)
	}
	if line, _, _ := ask("zzzz\t\r"); line != "zzzz" {
		t.Error(line)
	}
	for _, keys := range []string{"\x03", "\x04", "unriv\x03", ""} {
		if _, _, err := ask(keys); err == nil || err.Error() != "cancelled" {
			t.Errorf("%q: %v", keys, err)
		}
	}
}

func TestReadWordsIsOnlyForMissingWords(t *testing.T) {
	const words = "unrivaled spirits undercoat energetic flaccid playtime"
	var out, errb bytes.Buffer
	asked := 0
	env := Env{In: strings.NewReader(""), Out: &out, Err: &errb, ReadWords: func() (string, error) { asked++; return words, nil }}
	if code := Run([]string{"decode"}, "test", env); code != 0 || asked != 1 || !strings.Contains(out.String(), "48.8583688, 2.2944812") {
		t.Error(code, asked, out.String())
	}
	if code := Run([]string{"check", words}, "test", env); code != 0 || asked != 1 {
		t.Error(code, asked)
	}
	if code := Run([]string{"encode"}, "test", env); code != 2 || asked != 1 {
		t.Error(code, asked)
	}
	env.ReadWords = nil
	if code := Run([]string{"decode"}, "test", env); code != 2 {
		t.Error(code)
	}
}
