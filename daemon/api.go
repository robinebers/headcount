package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (f *fleet) tools() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "headcountd", Version: "0.1.0"}, nil)
	type machines struct {
		Machines []Machine `json:"machines"`
	}
	type lookup struct {
		ID string `json:"id" jsonschema:"Machine ID from list_machines"`
	}
	type warnings struct {
		Alerts []Alert `json:"alerts"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "list_machines", Description: "Show this machine and peers heard within a day, including stale readings."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, machines, error) {
			return nil, machines{f.snapshot(time.Now())}, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "get_machine", Description: "Look up the latest reading by machine ID."},
		func(_ context.Context, _ *mcp.CallToolRequest, in lookup) (*mcp.CallToolResult, Machine, error) {
			for _, m := range f.snapshot(time.Now()) {
				if m.ID == in.ID {
					return nil, m, nil
				}
			}
			return nil, Machine{}, fmt.Errorf("unknown machine ID")
		})
	mcp.AddTool(s, &mcp.Tool{Name: "list_alerts", Description: "List high and critical readings on live machines."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, warnings, error) {
			return nil, warnings{alerts(f.snapshot(time.Now()))}, nil
		})
	return s
}

func (f *fleet) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	rc := http.NewResponseController(w)
	for {
		data, err := json.Marshal(f.snapshot(time.Now()))
		if err != nil {
			return
		}
		rc.SetWriteDeadline(time.Now().Add(2 * interval))
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil || rc.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

func (f *fleet) handler(auth, ingest string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /machines", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, f.snapshot(time.Now()))
	})
	mux.HandleFunc("GET /alerts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, alerts(f.snapshot(time.Now())))
	})
	mux.HandleFunc("GET /events", f.events)
	server := f.tools()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))

	routes := http.NewServeMux()
	routes.Handle("/", bearer(auth, mux))
	if ingest != "" {
		routes.Handle("POST /ingest", bearer(ingest, http.HandlerFunc(f.ingest)))
	}
	return http.NewCrossOriginProtection().Handler(routes)
}

func (f *fleet) ingest(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	if err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	h, err := decodeHello(data)
	if err != nil {
		http.Error(w, "invalid hello", http.StatusBadRequest)
		return
	}
	if !f.hear(h, time.Now()) {
		http.Error(w, "peer limit reached", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func bearer(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

var pushClient = &http.Client{
	Timeout:       4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func push(ctx context.Context, url, token string, data []byte) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		log.Print("invalid push URL")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := pushClient.Do(req)
	if err != nil {
		log.Printf("push: %v", err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		log.Printf("push: %s", res.Status)
	}
}
