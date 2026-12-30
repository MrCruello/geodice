// Package web holds the user interface shared by the desktop and server
// versions.
package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"strings"
)

//go:embed ui/index.html ui/app.css ui/app.js ui/worker.js ui/worker-embedded.js ui/icon.svg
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
	return inline(policy("script-src 'unsafe-inline'", "img-src data:"), "")
}

// Map service of the single-file version, and the default of the server.
const (
	osmHost        = "https://tile.openstreetmap.org"
	OSMTiles       = osmHost + "/{z}/{x}/{y}.png"
	OSMAttribution = `&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors`
)

// Standalone returns a document that contains the program itself, so that it
// works as a single file in a browser. Without a map, its content policy
// forbids every network request; with one, it allows only map images.
func Standalone(withMap bool) (string, error) {
	wasm, err := Generated.ReadFile("generated/geodice.wasm")
	if err != nil {
		return "", err
	}
	exec, err := Generated.ReadFile("generated/wasm_exec.js")
	if err != nil {
		return "", err
	}
	var packed bytes.Buffer
	z, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := z.Write(wasm); err != nil {
		return "", err
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	var data strings.Builder
	// Scripts of an unknown type are not run: they only carry text.
	add := func(id, text string) error {
		if strings.Contains(strings.ToLower(text), "</script") {
			return fmt.Errorf("web: %s cannot be embedded", id)
		}
		fmt.Fprintf(&data, "<script type=\"text/plain\" id=\"%s\">%s</script>\n", id, text)
		return nil
	}
	errs := []error{
		add("core-js", string(exec)+"\n"+read("worker-embedded.js")),
		add("core-wasm", base64.StdEncoding.EncodeToString(packed.Bytes())),
	}
	img, meta := "img-src data:", ""
	if withMap {
		img += " " + osmHost
		meta = fmt.Sprintf("\n<meta name=\"referrer\" content=\"strict-origin-when-cross-origin\">\n<meta name=\"geodice-tiles\" content=\"%s\">\n<meta name=\"geodice-attribution\" content=\"%s\">",
			OSMTiles, html.EscapeString(OSMAttribution))
		for _, f := range []string{"js", "css"} {
			b, err := Leaflet.ReadFile("leaflet/leaflet." + f)
			errs = append(errs, err, add("leaflet-"+f, string(b)))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return "", err
	}
	p := policy("script-src 'unsafe-inline' 'wasm-unsafe-eval' blob:", "worker-src blob:", img)
	return inline(p+meta, data.String()), nil
}

func policy(rules ...string) string {
	return `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; ` + strings.Join(rules, "; ") +
		`; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">`
}

func inline(head, data string) string {
	h := Index(head)
	for _, r := range [][2]string{
		{`<link rel="stylesheet" href="app.css">`, "<style>" + read("app.css") + "</style>"},
		{`<script src="app.js"></script>`, data + "<script>" + read("app.js") + "</script>"},
		{`href="icon.svg"`, `href="data:image/svg+xml;base64,` + base64.StdEncoding.EncodeToString([]byte(read("icon.svg"))) + `"`},
	} {
		if !strings.Contains(h, r[0]) {
			panic("web: index.html has changed: " + r[0])
		}
		h = strings.Replace(h, r[0], r[1], 1)
	}
	return h
}
