package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/MrCruello/geodice/web"
)

var baseRE = regexp.MustCompile(`^/([A-Za-z0-9._~-]+/)*$`)

func cleanBase(p string) (string, error) {
	p = "/" + strings.Trim(p, "/") + "/"
	if p == "//" {
		p = "/"
	}
	if !baseRE.MatchString(p) || path.Clean(p)+"/" != p && p != "/" {
		return "", fmt.Errorf("invalid base path %q", p)
	}
	return p, nil
}

var tileHostRE = regexp.MustCompile(`^(\{s\}\.)?[A-Za-z0-9.-]+(:\d+)?$`)

// tileSource returns the content policy source for a tile address.
func tileSource(tile string) (string, error) {
	if tile == "" {
		return "", nil
	}
	bad := errors.New("invalid tile URL: use an address such as https://tile.example.org/{z}/{x}/{y}.png")
	for _, p := range []string{"{z}", "{x}", "{y}"} {
		if !strings.Contains(tile, p) {
			return "", bad
		}
	}
	scheme, rest, ok := strings.Cut(tile, "://")
	host, _, slash := strings.Cut(rest, "/")
	if !ok || !slash || scheme != "https" && scheme != "http" || !tileHostRE.MatchString(host) {
		return "", bad
	}
	if _, err := url.Parse(scheme + "://" + strings.Replace(host, "{s}", "a", 1)); err != nil {
		return "", bad
	}
	return scheme + "://" + strings.Replace(host, "{s}", "*", 1), nil
}

type file struct {
	ctype, etag string
	raw, gz     []byte
}

func newFile(ctype string, raw []byte) (*file, error) {
	f := &file{ctype: ctype, raw: raw}
	h := sha256.Sum256(raw)
	f.etag = hex.EncodeToString(h[:12])
	var b bytes.Buffer
	w, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	f.gz = b.Bytes()
	return f, nil
}

func newHandler(c config) (http.Handler, error) {
	head := ""
	img := "img-src 'self' data:"
	if c.tileURL != "" {
		src, err := tileSource(c.tileURL)
		if err != nil {
			return nil, err
		}
		img += " " + src
		head = fmt.Sprintf("<meta name=\"geodice-tiles\" content=\"%s\">\n<meta name=\"geodice-attribution\" content=\"%s\">",
			html.EscapeString(c.tileURL), html.EscapeString(c.attribution))
	}
	csp := "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; " + img +
		"; connect-src 'self'; worker-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

	files := map[string]*file{}
	add := func(name, ctype string, raw []byte, err error) error {
		if err != nil {
			return err
		}
		f, err := newFile(ctype, raw)
		files[name] = f
		return err
	}
	const js, css = "text/javascript; charset=utf-8", "text/css; charset=utf-8"
	if err := add("", "text/html; charset=utf-8", []byte(web.Index(head)), nil); err != nil {
		return nil, err
	}
	for _, f := range []struct {
		fsys             fs.FS
		dir, name, ctype string
	}{
		{web.UI, "ui/", "app.css", css}, {web.UI, "ui/", "app.js", js}, {web.UI, "ui/", "worker.js", js},
		{web.UI, "ui/", "icon.svg", "image/svg+xml"},
		{web.Leaflet, "", "leaflet/leaflet.js", js}, {web.Leaflet, "", "leaflet/leaflet.css", css},
		{web.Generated, "generated/", "wasm_exec.js", js}, {web.Generated, "generated/", "geodice.wasm", "application/wasm"},
	} {
		raw, err := fs.ReadFile(f.fsys, f.dir+f.name)
		if err := add(f.name, f.ctype, raw, err); err != nil {
			return nil, fmt.Errorf("this program was built without its web files; use the build script: %w", err)
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// Tile services such as OpenStreetMap require the site's origin.
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/healthz" || r.URL.Path == c.basePath+"healthz" {
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Type", "text/plain; charset=utf-8")
			fmt.Fprintln(w, "ok")
			return
		}
		if c.basePath != "/" && r.URL.Path+"/" == c.basePath {
			// Relative, so that it is right whatever the proxy does.
			h.Set("Location", path.Base(c.basePath)+"/")
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
		name, ok := strings.CutPrefix(r.URL.Path, c.basePath)
		f := files[name]
		if !ok || f == nil {
			http.NotFound(w, r)
			return
		}
		body, tag := f.raw, f.etag
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			h.Set("Content-Encoding", "gzip")
			body, tag = f.gz, tag+"-gz"
		}
		tag = `"` + tag + `"`
		h.Set("Vary", "Accept-Encoding")
		h.Set("Cache-Control", "no-cache") // always revalidated with the ETag
		h.Set("ETag", tag)
		h.Set("Content-Type", f.ctype)
		if strings.Contains(r.Header.Get("If-None-Match"), strings.Trim(tag, `"`)+`"`) {
			h.Del("Content-Encoding")
			w.WriteHeader(http.StatusNotModified)
			return
		}
		h.Set("Content-Length", fmt.Sprint(len(body)))
		if r.Method == http.MethodGet {
			w.Write(body)
		}
	}), nil
}

func acceptsGzip(v string) bool {
	for _, p := range strings.Split(v, ",") {
		name, q, _ := strings.Cut(strings.TrimSpace(p), ";")
		if strings.TrimSpace(name) == "gzip" {
			q = strings.ReplaceAll(q, " ", "")
			return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
		}
	}
	return false
}
