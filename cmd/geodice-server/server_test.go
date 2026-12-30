package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func parse(env map[string]string, args ...string) (config, error) {
	return parseConfig(args, func(k string) string { return env[k] }, io.Discard)
}

func TestPortOption(t *testing.T) {
	for _, c := range []struct {
		env  string
		args []string
		want int
	}{
		{"", nil, 8080}, {"", []string{"--port", "9000"}, 9000}, {"", []string{"-port=1"}, 1},
		{"7000", nil, 7000}, {"7000", []string{"--port=65535"}, 65535},
	} {
		got, err := parse(map[string]string{"GEODICE_PORT": c.env}, c.args...)
		if err != nil || got.port != c.want {
			t.Errorf("%+v: %d %v", c, got.port, err)
		}
	}
	for _, p := range []string{"0", "65536", "-1", "http", "80 80", ""} {
		if _, err := parse(nil, "--port="+p); err == nil {
			t.Errorf("port %q accepted", p)
		}
	}
	if _, err := parse(map[string]string{"GEODICE_PORT": "99999"}); err == nil {
		t.Error("invalid GEODICE_PORT accepted")
	}
}

func TestBusyPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, _ := parse(nil, "--port", strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
	if err := run(c); err == nil || !strings.Contains(err.Error(), "--port") {
		t.Errorf("got %v", err)
	}
}

func TestOtherOptions(t *testing.T) {
	for in, want := range map[string]string{"/": "/", "": "/", "geo": "/geo/", "/a/b/": "/a/b/"} {
		if c, err := parse(nil, "--base-path="+in); err != nil || c.basePath != want {
			t.Errorf("%q: %q %v", in, c.basePath, err)
		}
	}
	for _, a := range []string{"--base-path=/a b", "--base-path=/../x", "--base-path=/a//b", "--tile-url=javascript:{z}{x}{y}",
		"--tile-url=https://a.example; script-src */{z}/{x}/{y}", "--tile-url=https://a.example/", "stray"} {
		if _, err := parse(nil, a); err == nil {
			t.Errorf("%s accepted", a)
		}
	}
	if s, _ := tileSource("https://{s}.tiles.example:8443/{z}/{x}/{y}.png?key=1"); s != "https://*.tiles.example:8443" {
		t.Error(s)
	}
}

func TestHandler(t *testing.T) {
	c, err := parse(nil, "--base-path=/tools/geodice", `--tile-attribution="><script>x</script>`)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newHandler(c)
	if err != nil {
		t.Skip("web files not built:", err)
	}
	get := func(method, path string, hdr ...string) *http.Response {
		r := httptest.NewRequest(method, path, nil)
		for i := 0; i < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}
	for path, want := range map[string]int{
		"/tools/geodice/": 200, "/tools/geodice/app.js": 200, "/tools/geodice/geodice.wasm": 200,
		"/tools/geodice/leaflet/leaflet.js": 200, "/tools/geodice/healthz": 200, "/healthz": 200,
		"/tools/geodice": 301, "/": 404, "/app.js": 404, "/tools/geodice/nope": 404, "/tools/geodice/leaflet/": 404,
		"/tools/geodice/../../main.go": 404,
	} {
		r := get("GET", path)
		if r.StatusCode != want {
			t.Errorf("%s: %d, want %d", path, r.StatusCode, want)
		}
		if p := r.Header.Get("Content-Security-Policy"); !strings.Contains(p, "img-src 'self' data: https://tile.openstreetmap.org;") {
			t.Errorf("%s: policy %q", path, p)
		}
	}
	if l := get("GET", "/tools/geodice").Header.Get("Location"); l != "geodice/" {
		t.Error(l)
	}
	if r := get("POST", "/tools/geodice/"); r.StatusCode != 405 {
		t.Error(r.StatusCode)
	}
	body, _ := io.ReadAll(get("GET", "/tools/geodice/").Body)
	if strings.Contains(string(body), "<script>x") {
		t.Error("attribution not escaped")
	}
	r := get("GET", "/tools/geodice/geodice.wasm", "Accept-Encoding", "br, gzip")
	tag := r.Header.Get("ETag")
	if r.Header.Get("Content-Encoding") != "gzip" || r.Header.Get("Content-Type") != "application/wasm" {
		t.Error(r.Header)
	}
	for _, m := range []string{tag, "W/" + tag, `"x", ` + tag} {
		if r := get("GET", "/tools/geodice/geodice.wasm", "Accept-Encoding", "gzip", "If-None-Match", m); r.StatusCode != 304 {
			t.Error(m, r.StatusCode)
		}
	}
	if r := get("GET", "/tools/geodice/geodice.wasm", "Accept-Encoding", "gzip;q=0"); r.Header.Get("Content-Encoding") != "" {
		t.Error("gzip sent although refused")
	}
}
