// Command geodice-server serves the geodice web page. All calculations happen
// in the visitor's browser: the server only delivers static files.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

var version = "dev"

func main() {
	cfg, err := parseConfig(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "geodice-server:", err)
		os.Exit(2)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "geodice-server:", err)
		os.Exit(1)
	}
}

type config struct {
	host, basePath, tileURL, attribution string
	port                                 int
}

func parseConfig(args []string, getenv func(string) string, out io.Writer) (config, error) {
	var c config
	env := func(name, def string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return def
	}
	fs := flag.NewFlagSet("geodice-server", flag.ContinueOnError)
	fs.SetOutput(out)
	port := fs.String("port", env("GEODICE_PORT", "8080"), "TCP port to listen on (GEODICE_PORT)")
	fs.StringVar(&c.host, "host", env("GEODICE_HOST", "127.0.0.1"), "address to listen on; use 0.0.0.0 if the reverse proxy is on another machine (GEODICE_HOST)")
	fs.StringVar(&c.basePath, "base-path", env("GEODICE_BASE_PATH", "/"), "path under which the proxy publishes geodice, if it forwards the full path (GEODICE_BASE_PATH)")
	fs.StringVar(&c.tileURL, "tile-url", env("GEODICE_TILE_URL", "https://tile.openstreetmap.org/{z}/{x}/{y}.png"), "map tile address; \"none\" removes the map (GEODICE_TILE_URL)")
	fs.StringVar(&c.attribution, "tile-attribution", env("GEODICE_TILE_ATTRIBUTION", `&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors`), "map credit, as HTML (GEODICE_TILE_ATTRIBUTION)")
	show := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if *show {
		fmt.Fprintln(out, "geodice-server", version)
		return c, flag.ErrHelp
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	var err error
	if c.port, err = strconv.Atoi(*port); err != nil || c.port < 1 || c.port > 65535 {
		return c, fmt.Errorf("invalid port %q: use a number from 1 to 65535", *port)
	}
	if c.basePath, err = cleanBase(c.basePath); err != nil {
		return c, err
	}
	if c.tileURL == "none" {
		c.tileURL = ""
	}
	if _, err := tileSource(c.tileURL); err != nil {
		return c, err
	}
	return c, nil
}

func run(c config) error {
	h, err := newHandler(c)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(c.host, strconv.Itoa(c.port))
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("cannot listen on %s: %w\nIs another program using this port? Choose another one with --port", addr, err)
	}
	log.Printf("geodice-server %s listening on http://%s%s", version, l.Addr(), c.basePath)
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      2 * time.Minute, // slow connections, for a file of a few MB
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
}
