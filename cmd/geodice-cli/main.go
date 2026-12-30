// Command geodice-cli converts coordinates to six words and back, offline.
package main

import (
	"fmt"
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
	}
	os.Exit(cli.Run(os.Args[1:], version, env))
}
