// Package web holds the user interface shared by the desktop and server
// versions.
package web

import (
	"embed"
	"encoding/base64"
	"strings"
)

//go:embed ui/index.html ui/app.css ui/app.js ui/worker.js ui/icon.svg
var UI embed.FS

//go:embed leaflet
var Leaflet embed.FS

// The build script puts the WebAssembly program here. It is embedded as a
// directory so that the code also compiles before the first build.
//
//go:embed all:generated
var Generated embed.FS

func read(name string) string {
	b, err := UI.ReadFile("ui/" + name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// Index returns index.html with extra elements added to its head.
func Index(head string) string {
	return strings.Replace(read("index.html"), "<!--head-->", head, 1)
}

// SinglePage returns the whole interface as one document, for the desktop
// window. Its content policy forbids every kind of network request.
func SinglePage() string {
	csp := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'">`
	h := Index(csp)
	for _, r := range [][2]string{
		{`<link rel="stylesheet" href="app.css">`, "<style>" + read("app.css") + "</style>"},
		{`<script src="app.js"></script>`, "<script>" + read("app.js") + "</script>"},
		{`href="icon.svg"`, `href="data:image/svg+xml;base64,` + base64.StdEncoding.EncodeToString([]byte(read("icon.svg"))) + `"`},
	} {
		if !strings.Contains(h, r[0]) {
			panic("web: index.html has changed: " + r[0])
		}
		h = strings.Replace(h, r[0], r[1], 1)
	}
	return h
}
