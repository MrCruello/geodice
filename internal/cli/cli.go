// Package cli is the command line version of geodice.
package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/MrCruello/geodice/internal/app"
	"github.com/MrCruello/geodice/internal/codec"
	"github.com/MrCruello/geodice/internal/coords"
)

const usage = `geodice: any place on Earth, to the metre, in six words. Works offline.

  geodice-cli encode [--format NAME] [--password] [--json] COORDINATE
  geodice-cli decode [--password] [--json] SIX WORDS
  geodice-cli check  [--json] SIX WORDS
  geodice-cli passphrase

Without SIX WORDS, decode and check ask for them, and the Tab key completes
each word.

  --password  ask for a password, or read it from the first line of the input
              when the input is not a keyboard
  --format    %s
  --json      machine-readable output

Exit status: 0 success, 1 the coordinate or words are not valid, 2 wrong usage.
`

// Env is the outside world as seen by the command line.
type Env struct {
	In           io.Reader
	Out, Err     io.Writer
	ReadPassword func(prompt string) (string, error) // nil if In is not a terminal
	ReadWords    func() (string, error)              // the same; see AskWords
}

// Run executes one command and returns the exit status.
func Run(args []string, version string, env Env) int {
	var ids []string
	for _, f := range coords.Formats {
		ids = append(ids, f.ID)
	}
	help := fmt.Sprintf(usage, "auto, "+strings.Join(ids, ", "))
	bad := func(msg string) int {
		fmt.Fprintf(env.Err, "geodice-cli: %s\n\n%s", msg, help)
		return 2
	}
	if len(args) == 0 {
		return bad("no command given")
	}
	cmd := args[0]
	var format string
	var ask, asJSON bool
	var rest []string
	for i := 1; i < len(args); i++ {
		// Coordinates may start with a minus sign, so only known options count.
		switch a := args[i]; {
		case a == "--password":
			ask = true
		case a == "--json":
			asJSON = true
		case a == "--format" && i+1 < len(args):
			i++
			format = args[i]
		case strings.HasPrefix(a, "--format="):
			format = a[len("--format="):]
		case strings.HasPrefix(a, "--"):
			return bad("unknown option " + a)
		default:
			rest = append(rest, a)
		}
	}
	text := strings.Join(rest, " ")
	switch cmd {
	case "help", "-h", "--help", "/?":
		fmt.Fprint(env.Out, help)
		return 0
	case "version", "--version":
		fmt.Fprintln(env.Out, "geodice", version)
		return 0
	case "encode", "decode", "check":
		if text == "" && cmd != "encode" && env.ReadWords != nil {
			var err error
			if text, err = env.ReadWords(); err != nil {
				fmt.Fprintln(env.Err, "geodice-cli:", err)
				return 1
			}
		}
		if text == "" {
			return bad(cmd + " needs a coordinate or six words")
		}
	case "passphrase":
	default:
		return bad("unknown command " + cmd)
	}

	fail := func(err error) int {
		if asJSON {
			out := map[string]any{"error": err.Error()}
			var p *codec.Problem
			if errors.As(err, &p) {
				out["problem"] = p
			}
			json.NewEncoder(env.Out).Encode(out)
			return 1
		}
		fmt.Fprintln(env.Err, err)
		var p *codec.Problem
		if errors.As(err, &p) {
			for _, u := range p.Unknown {
				if len(u.Similar) > 0 {
					fmt.Fprintf(env.Err, "Similar to %q: %s\n", u.Word, strings.Join(u.Similar, ", "))
				}
			}
			for _, s := range p.Suggestions {
				fmt.Fprintf(env.Err, "Did you mean: %s  (%s)\n", s.Words, s.Reason)
			}
		}
		return 1
	}
	password := ""
	if ask && (cmd == "encode" || cmd == "decode") {
		var err error
		if password, err = readPassword(env, cmd == "encode"); err != nil {
			return fail(err)
		}
	}
	show := func(v any, warnings []string, lines ...string) int {
		if asJSON {
			e := json.NewEncoder(env.Out)
			e.SetIndent("", "  ")
			e.Encode(v)
			return 0
		}
		for _, l := range lines {
			fmt.Fprintln(env.Out, l)
		}
		for _, w := range warnings {
			fmt.Fprintln(env.Err, "Note:", w)
		}
		return 0
	}

	switch cmd {
	case "encode":
		r, err := app.Encode(text, format, password)
		if err != nil {
			return fail(err)
		}
		return show(r, r.Warnings, r.Words)
	case "decode":
		r, err := app.Decode(text, password)
		if errors.Is(err, app.ErrPasswordNeeded) {
			err = errors.New("these words are protected; add --password")
		}
		if err != nil {
			return fail(err)
		}
		var lines []string
		for _, f := range coords.Formats {
			if v := r.Place.Formats[f.ID]; v != "" {
				lines = append(lines, fmt.Sprintf("%-26s %s", f.Name, v))
			}
		}
		return show(r, r.Warnings, lines...)
	case "check":
		r := app.Check(text)
		if !r.OK {
			return fail(r.Problem)
		}
		kind := "not protected"
		if r.Protected {
			kind = "protected with a password"
		}
		return show(r, nil, "No errors found ("+kind+").")
	default:
		p, err := app.Passphrase()
		if err != nil {
			return fail(err)
		}
		return show(p, nil, p)
	}
}

func readPassword(env Env, twice bool) (string, error) {
	var p string
	var err error
	if env.ReadPassword == nil {
		p, err = bufio.NewReader(env.In).ReadString('\n')
		if errors.Is(err, io.EOF) {
			err = nil
		}
		p = strings.TrimRight(p, "\r\n")
	} else if p, err = env.ReadPassword("Password: "); err == nil && twice {
		var again string
		if again, err = env.ReadPassword("Repeat the password: "); err == nil && again != p {
			err = errors.New("the passwords are not the same")
		}
	}
	if err == nil && p == "" {
		err = errors.New("the password is empty")
	}
	return p, err
}
