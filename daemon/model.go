package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	interval = 5 * time.Second
	liveFor  = 16 * time.Second
	keepFor  = 24 * time.Hour
)

type Hello struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Reading Reading `json:"reading"`
}

type Reading struct {
	CPU           float64  `json:"cpu"`
	Temperature   *float64 `json:"temperature,omitempty"`
	MemoryUsed    int64    `json:"memoryUsed"`
	MemoryTotal   int64    `json:"memoryTotal"`
	MemoryIsTight bool     `json:"memoryIsTight"`
	DiskFree      int64    `json:"diskFree"`
	DiskTotal     int64    `json:"diskTotal"`
	GPUs          []GPU    `json:"gpus,omitempty"`
}

type GPU struct {
	Name        string  `json:"name"`
	Utilization float64 `json:"utilization"`
	VRAMUsed    int64   `json:"vramUsed"`
	VRAMTotal   int64   `json:"vramTotal"`
	Temperature float64 `json:"temperature"`
}

// Like Swift's Codable, accept unknown keys but require every non-optional
// reading, including false and zero. Missing diskFree would raise a false alert.
func decodeHello(data []byte) (Hello, error) {
	var h Hello
	if err := json.Unmarshal(data, &h); err != nil {
		return h, err
	}
	if h.ID == "" || h.Name == "" || h.Reading.CPU < 0 || h.Reading.CPU > 1 {
		return h, fmt.Errorf("invalid hello")
	}
	var fields struct {
		Reading map[string]json.RawMessage `json:"reading"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return h, err
	}
	for _, key := range []string{"cpu", "memoryUsed", "memoryTotal", "memoryIsTight", "diskFree", "diskTotal"} {
		if v := fields.Reading[key]; v == nil || string(v) == "null" {
			return h, fmt.Errorf("missing %s", key)
		}
	}
	return h, nil
}

type Machine struct {
	Hello
	HeardAt time.Time `json:"heardAt"`
	Live    bool      `json:"live"`
}

type fleet struct {
	mu    sync.Mutex
	local Machine
	peers map[string]Machine
}

func (f *fleet) update(h Hello, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.local = Machine{Hello: h, HeardAt: now}
	for id, peer := range f.peers {
		if now.Sub(peer.HeardAt) >= keepFor {
			delete(f.peers, id)
		}
	}
}

func (f *fleet) hear(h Hello, now time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if h.ID == f.local.ID {
		return true
	}
	// UDP is unauthenticated. Bound the number of distinct IDs retained.
	if _, known := f.peers[h.ID]; !known && len(f.peers) >= 1024 {
		return false
	}
	f.peers[h.ID] = Machine{Hello: h, HeardAt: now}
	return true
}

func (f *fleet) snapshot(now time.Time) []Machine {
	f.mu.Lock()
	defer f.mu.Unlock()
	machines := make([]Machine, 0, len(f.peers)+1)
	local := f.local
	local.Live = now.Sub(local.HeardAt) < liveFor
	machines = append(machines, local)
	for _, peer := range f.peers {
		age := now.Sub(peer.HeardAt)
		if age >= keepFor {
			continue
		}
		peer.Live = age < liveFor
		machines = append(machines, peer)
	}
	slices.SortFunc(machines[1:], func(a, b Machine) int { return strings.Compare(a.ID, b.ID) })
	return machines
}

type Alert struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Metric string `json:"metric"`
	Level  string `json:"level"`
}

func alerts(machines []Machine) []Alert {
	out := []Alert{}
	for _, m := range machines {
		if !m.Live {
			continue
		}
		add := func(metric string, high, critical bool) {
			if critical {
				out = append(out, Alert{m.ID, m.Name, metric, "critical"})
			} else if high {
				out = append(out, Alert{m.ID, m.Name, metric, "high"})
			}
		}
		r := m.Reading
		if t := r.Temperature; t != nil {
			add("temperature", *t >= 90, *t >= 100)
		}
		add("cpu", r.CPU >= 0.7, r.CPU >= 0.9)
		add("memory", false, r.MemoryIsTight)
		add("disk", r.DiskFree < 100_000_000_000, r.DiskFree < 50_000_000_000)
		for i, g := range r.GPUs {
			prefix := fmt.Sprintf("gpus[%d].", i)
			add(prefix+"temperature", g.Temperature >= 90, g.Temperature >= 100)
			add(prefix+"utilization", g.Utilization >= 0.7, g.Utilization >= 0.9)
			if g.VRAMTotal > 0 {
				ratio := float64(g.VRAMUsed) / float64(g.VRAMTotal)
				add(prefix+"vram", ratio >= 0.7, ratio >= 0.9)
			}
		}
	}
	return out
}
