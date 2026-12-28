package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type options struct {
	addr, pushURL, pushToken string
	stdio, noUDP             bool
}

func parseFlags(fs *flag.FlagSet, args []string) (options, error) {
	var opts options
	fs.StringVar(&opts.addr, "listen", "127.0.0.1:7980", "HTTP and MCP listen address")
	fs.BoolVar(&opts.stdio, "stdio", false, "serve MCP on stdin/stdout instead of HTTP")
	fs.BoolVar(&opts.noUDP, "no-udp", false, "disable LAN and Tailscale discovery")
	fs.StringVar(&opts.pushURL, "push-url", os.Getenv("HEADCOUNT_PUSH_URL"), "HTTPS ingest URL")
	pushToken := fs.String("push-token", "", "bearer token for push (defaults to HEADCOUNT_PUSH_TOKEN)")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if *pushToken == "" {
		*pushToken = os.Getenv("HEADCOUNT_PUSH_TOKEN")
	}
	opts.pushToken = *pushToken
	return opts, nil
}

func main() {
	opts, err := parseFlags(flag.CommandLine, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if opts.pushURL != "" {
		u, err := url.Parse(opts.pushURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || opts.pushToken == "" {
			log.Fatal("push requires an HTTPS URL and token")
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h, err := identity()
	if err != nil {
		log.Fatal(err)
	}
	last, err := cpuTicks()
	if err != nil {
		log.Fatal(err)
	}
	h.Reading, err = last.read(ctx)
	if err != nil {
		log.Fatal(err)
	}
	f := &fleet{peers: make(map[string]Machine)}
	f.update(h, time.Now())

	var conn *net.UDPConn
	if !opts.noUDP {
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{Port: port})
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		go listen(conn, f)
	}
	go monitor(ctx, f, h, last, conn, opts.pushURL, opts.pushToken)

	if opts.stdio {
		err = f.tools().Run(ctx, &mcp.StdioTransport{})
	} else {
		server := &http.Server{
			Addr:         opts.addr,
			Handler:      f.handler(os.Getenv("HEADCOUNT_AUTH_TOKEN"), os.Getenv("HEADCOUNT_INGEST_TOKEN")),
			ReadTimeout:  10 * time.Second,
			WriteTimeout: 10 * time.Second,
			IdleTimeout:  time.Minute,
		}
		go func() { <-ctx.Done(); server.Close() }()
		err = server.ListenAndServe()
	}
	if err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

func monitor(ctx context.Context, f *fleet, h Hello, last ticks, conn *net.UDPConn, pushURL, pushToken string) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var peers []net.IP
	var refreshed time.Time
	for {
		if conn != nil && time.Since(refreshed) >= time.Minute {
			peers = tailscale(ctx)
			refreshed = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		reading, err := last.read(ctx)
		if err != nil {
			log.Print(err)
			continue
		}
		h.Reading = reading
		f.update(h, time.Now())
		data, err := json.Marshal(h)
		if err != nil {
			log.Print(err)
			continue
		}
		if conn != nil {
			announce(conn, peers, h, data)
		}
		if pushURL != "" {
			go push(ctx, pushURL, pushToken, data)
		}
	}
}
