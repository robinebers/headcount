package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const swiftHello = `{"id":"peer","name":"Mac","reading":{"cpu":0.7,"memoryUsed":4294967296,"memoryTotal":8589934592,"memoryIsTight":false,"diskFree":100000000000,"diskTotal":500000000000}}`

func TestHello(t *testing.T) {
	h, err := decodeHello([]byte(swiftHello))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(h)
	if err != nil || string(data) != swiftHello {
		t.Fatalf("wire packet %s, %v", data, err)
	}
	withTemp := strings.Replace(swiftHello, `"cpu":0.7`, `"cpu":0.7,"temperature":72.5`, 1)
	h, err = decodeHello([]byte(withTemp))
	if err != nil || h.Reading.Temperature == nil || *h.Reading.Temperature != 72.5 {
		t.Fatalf("temperature: %+v, %v", h, err)
	}
	h.Reading.GPUs = parseGPUs([]byte("NVIDIA GeForce RTX 5070 Ti, 70, 136, 16303, 39\n"))
	want := []GPU{{"NVIDIA GeForce RTX 5070 Ti", 0.7, 136 << 20, 16303 << 20, 39}}
	if !slices.Equal(h.Reading.GPUs, want) {
		t.Fatalf("gpus: %+v", h.Reading.GPUs)
	}
	data, err = json.Marshal(h)
	if err != nil || !strings.Contains(string(data), `"gpus":[{"name":"NVIDIA GeForce RTX 5070 Ti","utilization":0.7,"vramUsed":142606336,"vramTotal":17094934528,"temperature":39}]`) {
		t.Fatalf("GPU packet %s, %v", data, err)
	}
}

func TestOnlinePeers(t *testing.T) {
	ips := onlinePeers([]byte(`{"Peer":{
		"a":{"OS":"macOS","Online":true,"TailscaleIPs":["fd00::1","100.64.0.1"]},
		"b":{"OS":"linux","Online":true,"TailscaleIPs":["100.64.0.2","100.64.0.3"]},
		"c":{"OS":"linux","Online":false,"TailscaleIPs":["100.64.0.4"]},
		"d":{"OS":"windows","Online":true,"TailscaleIPs":["100.64.0.5"]}
	}}`))
	var got []string
	for _, ip := range ips {
		got = append(got, ip.String())
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"100.64.0.1", "100.64.0.2"}) {
		t.Fatalf("targets: %v", got)
	}
}

func TestAlerts(t *testing.T) {
	for _, tc := range []struct {
		temp, cpu float64
		free      int64
		tight     bool
		want      []string
	}{
		{89.9, 0.69, 100_000_000_000, false, nil},
		{90, 0.7, 50_000_000_000, false, []string{"temperature high", "cpu high", "disk high", "gpus[0].temperature high", "gpus[0].utilization high", "gpus[0].vram high"}},
		{100, 0.9, 49_999_999_999, true, []string{"temperature critical", "cpu critical", "memory critical", "disk critical", "gpus[0].temperature critical", "gpus[0].utilization critical", "gpus[0].vram critical"}},
	} {
		r := Reading{Temperature: &tc.temp, CPU: tc.cpu, DiskFree: tc.free, MemoryIsTight: tc.tight,
			GPUs: []GPU{{Temperature: tc.temp, Utilization: tc.cpu, VRAMUsed: int64(tc.cpu * 100), VRAMTotal: 100}}}
		var got []string
		for _, a := range alerts([]Machine{{Hello: Hello{Reading: r}, Live: true}}) {
			got = append(got, a.Metric+" "+a.Level)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("at %v: got %v, want %v", tc.cpu, got, tc.want)
		}
	}
}

func testFleet() *fleet {
	f := &fleet{peers: make(map[string]Machine)}
	f.update(Hello{ID: "here", Name: "Linux", Reading: Reading{DiskFree: 200_000_000_000}}, time.Now())
	return f
}

func TestIngestAndExpiry(t *testing.T) {
	f := testFleet()
	disabled := httptest.NewRecorder()
	f.handler("", "").ServeHTTP(disabled, httptest.NewRequest("POST", "/ingest", strings.NewReader(swiftHello)))
	if disabled.Code != 404 || len(f.peers) != 0 {
		t.Fatalf("ingest without configuration: %d", disabled.Code)
	}
	handler := f.handler("read", "write")
	for _, tc := range []struct {
		method, path, token, body string
		status                    int
	}{
		{"GET", "/machines", "write", "", 401},
		{"POST", "/mcp", "", "", 401},
		{"POST", "/ingest", "", swiftHello, 401},
		{"POST", "/ingest", "read", swiftHello, 401},
		{"POST", "/ingest", "write", strings.Replace(swiftHello, "100000000000", "null", 1), 400},
		{"POST", "/ingest", "write", strings.Replace(swiftHello, `"memoryIsTight":false,`, "", 1), 400},
		{"POST", "/ingest", "write", swiftHello, 204},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, w.Code, tc.status)
		}
	}
	now := f.peers["peer"].HeardAt
	if now.IsZero() {
		t.Fatal("missing ingested peer")
	}
	for _, tc := range []struct {
		age   time.Duration
		count int
		live  bool
	}{
		{16*time.Second - time.Nanosecond, 2, true}, {16 * time.Second, 2, false},
		{24*time.Hour - time.Nanosecond, 2, false}, {24 * time.Hour, 1, false},
	} {
		ms := f.snapshot(now.Add(tc.age))
		if len(ms) != tc.count || (len(ms) > 1 && ms[1].Live != tc.live) || (len(alerts(ms)) > 0) != tc.live {
			t.Errorf("at %v: %+v", tc.age, ms)
		}
	}
}

func TestMCP(t *testing.T) {
	f := testFleet()
	peer, err := decodeHello([]byte(swiftHello))
	if err != nil {
		t.Fatal(err)
	}
	f.hear(peer, time.Now())
	server := httptest.NewServer(f.handler("", ""))
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	ms := f.snapshot(time.Now())
	for _, tc := range []struct {
		name string
		args map[string]string
		want any
	}{
		{"list_machines", nil, map[string]any{"machines": ms}},
		{"get_machine", map[string]string{"id": "peer"}, ms[1]},
		{"list_alerts", nil, map[string]any{"alerts": []Alert{{"peer", "Mac", "cpu", "high"}}}},
		{"get_machine", map[string]string{"id": "absent"}, nil},
	} {
		got, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		if got.IsError != (tc.want == nil) {
			t.Fatalf("%s: %+v", tc.name, got.Content)
		}
		if tc.want == nil {
			continue
		}
		data, err := json.Marshal(tc.want)
		if err != nil {
			t.Fatal(err)
		}
		var want any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if err := decoder.Decode(&want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.StructuredContent, want) {
			t.Errorf("%s: got %+v, want %s", tc.name, got.StructuredContent, data)
		}
	}
}
