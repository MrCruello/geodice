package cli

import (
	"bytes"
	"strings"
	"testing"
)

func run(in string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(args, "test", Env{In: strings.NewReader(in), Out: &out, Err: &errb})
	return code, out.String(), errb.String()
}

func TestCommands(t *testing.T) {
	code, words, _ := run("", "encode", "-33.8567844,", "151.2152967")
	if code != 0 || strings.TrimSpace(words) != "sandpaper crusher rundown thieving jailer seventeen" {
		t.Fatal(code, words)
	}
	if code, out, _ := run("", append([]string{"decode"}, strings.Fields(words)...)...); code != 0 || !strings.Contains(out, "-33.85678") {
		t.Error(code, out)
	}
	code, words, _ = run("pass word\r\n", "encode", "--password", "48.8583701, 2.2944813")
	if code != 0 {
		t.Fatal(code)
	}
	if code, out, note := run("pass word\n", "decode", "--password", words); code != 0 || !strings.Contains(out, "48.8583688, 2.2944812") || !strings.Contains(note, "cannot tell") {
		t.Error(code, out, note)
	}
	if code, _, msg := run("", "decode", words); code != 1 || !strings.Contains(msg, "--password") {
		t.Error(code, msg)
	}
	if code, out, _ := run("", "check", words); code != 0 || !strings.Contains(out, "protected with") {
		t.Error(code, out)
	}
	if code, _, msg := run("", "check", "crusher sandpaper rundown thieving jailer seventeen"); code != 1 || !strings.Contains(msg, "sandpaper crusher rundown") {
		t.Error(code, msg)
	}
	if code, out, _ := run("", "check", "--json", "zoom"); code != 1 || !strings.Contains(out, `"problem"`) {
		t.Error(code, out)
	}
	for _, a := range [][]string{{}, {"fly"}, {"encode"}, {"encode", "--secret", "1, 2"}} {
		if code, _, _ := run("", a...); code != 2 {
			t.Error(a, code)
		}
	}
	if code, _, _ := run("\n", "encode", "--password", "1, 2"); code != 1 {
		t.Error("empty password accepted")
	}
}
