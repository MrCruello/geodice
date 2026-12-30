// Command geodice-cli converts coordinates to six words and back, offline.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/MrCruello/geodice/internal/cli"
	"golang.org/x/term"
)

var version = "dev"

func main() {
	env := cli.Env{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		env.ReadPassword = func(prompt string) (string, error) {
			fmt.Fprint(os.Stderr, prompt)
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			return string(b), err
		}
		if screen := int(os.Stderr.Fd()); term.IsTerminal(screen) && prepareScreen() {
			env.ReadWords = func() (string, error) {
				old, err := term.MakeRaw(fd)
				if err != nil {
					return "", err
				}
				defer term.Restore(fd, old)
				width, height, _ := term.GetSize(screen)
				// The question goes to the error output, like that for the
				// password, so that the result can be sent to a file.
				return cli.AskWords(struct {
					io.Reader
					io.Writer
				}{os.Stdin, os.Stderr}, width, height)
			}
		}
	}
	os.Exit(cli.Run(os.Args[1:], version, env))
}
