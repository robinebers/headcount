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

func main() {
	addr := flag.String("listen", "127.0.0.1:7980", "HTTP and MCP listen address")
	stdio := flag.Bool("stdio", false, "serve MCP on stdin/stdout instead of HTTP")
	noUDP := flag.Bool("no-udp", false, "disable LAN and Tailscale discovery")
	pushURL := flag.String("push-url", os.Getenv("HEADCOUNT_PUSH_URL"), "HTTPS ingest URL")
	pushToken := flag.String("push-token", os.Getenv("HEADCOUNT_PUSH_TOKEN"), "bearer token for push")
	flag.Parse()
	if *pushURL != "" {
		u, err := url.Parse(*pushURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || *pushToken == "" {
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
	if !*noUDP {
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{Port: port})
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		go listen(conn, f)
	}
	go monitor(ctx, f, h, last, conn, *pushURL, *pushToken)

	if *stdio {
		err = f.tools().Run(ctx, &mcp.StdioTransport{})
	} else {
		server := &http.Server{
			Addr:         *addr,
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
