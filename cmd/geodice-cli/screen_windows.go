package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// prepareScreen makes older console windows understand cursor movements.
func prepareScreen() bool {
	h := windows.Handle(os.Stderr.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return false
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
