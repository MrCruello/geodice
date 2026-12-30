//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "The geodice window needs Windows. Use geodice-cli or geodice-server here.")
	os.Exit(1)
}
