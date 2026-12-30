//go:build js && wasm

// Command geodice-wasm exposes the geodice core to JavaScript.
package main

import (
	"syscall/js"

	"github.com/MrCruello/geodice/internal/app"
)

func main() {
	js.Global().Set("geodiceCall", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 2 {
			return `{"error":{"message":"invalid request"}}`
		}
		return app.Call(args[0].String(), args[1].String())
	}))
	select {}
}
