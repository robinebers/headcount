package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func identity() (Hello, error) {
	raw, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return Hello{}, err
	}
	id := bytes.TrimSpace(raw)
	if len(id) == 0 || string(id) == "uninitialized" {
		return Hello{}, errors.New("empty machine-id")
	}
	hash := sha256.Sum256(id)
	name, err := os.Hostname()
	return Hello{ID: base64.StdEncoding.EncodeToString(hash[:]), Name: name}, err
}

type ticks struct{ busy, total int64 }

func cpuTicks() (ticks, error) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return ticks{}, err
	}
	var user, nice, system, idle, iowait, irq, softirq, steal int64
	// Guest time is already counted in user and nice.
	_, err = fmt.Fscanf(bytes.NewReader(data), "cpu %d %d %d %d %d %d %d %d", &user, &nice, &system, &idle, &iowait, &irq, &softirq, &steal)
	busy := user + nice + system + irq + softirq + steal
	return ticks{busy, busy + idle + iowait}, err
}

func (last *ticks) read(ctx context.Context) (Reading, error) {
	var r Reading
	mem, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return r, err
	}
	var available int64 = -1
	for line := range strings.SplitSeq(string(mem), "\n") {
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			_, err = fmt.Sscanf(line, "MemTotal: %d kB", &r.MemoryTotal)
		case strings.HasPrefix(line, "MemAvailable:"):
			_, err = fmt.Sscanf(line, "MemAvailable: %d kB", &available)
		default:
			continue
		}
		if err != nil {
			return r, err
		}
	}
	if r.MemoryTotal == 0 || available < 0 {
		return r, errors.New("missing MemTotal or MemAvailable")
	}
	r.MemoryUsed = (r.MemoryTotal - available) * 1024
	r.MemoryTotal *= 1024
	pressure, _ := os.ReadFile("/proc/pressure/memory")
	var some float64
	fmt.Sscanf(string(pressure), "some avg10=%f", &some)
	r.MemoryIsTight = some >= 10

	var disk syscall.Statfs_t
	if err := syscall.Statfs("/", &disk); err != nil {
		return r, err
	}
	r.DiskFree = int64(disk.Bavail) * int64(disk.Bsize)
	r.DiskTotal = int64(disk.Blocks) * int64(disk.Bsize)
	r.Temperature = cpuTemperature()
	r.GPUs = gpus(ctx)

	// Include sensor collection in the first CPU sampling window.
	next, err := cpuTicks()
	if err != nil {
		return r, err
	}
	if total := next.total - last.total; total > 0 {
		r.CPU = min(1, max(0, float64(next.busy-last.busy)/float64(total)))
	}
	*last = next
	return r, nil
}

func readText(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func cpuTemperature() *float64 {
	var hottest *float64
	check := func(path string) {
		value, err := strconv.Atoi(readText(path))
		c := float64(value) / 1000
		if err == nil && (hottest == nil || c > *hottest) {
			hottest = &c
		}
	}
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, zone := range zones {
		switch readText(zone + "/type") {
		case "x86_pkg_temp", "cpu-thermal", "cpu_thermal":
			check(zone + "/temp")
		}
	}
	if hottest == nil {
		devices, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
		for _, dev := range devices {
			switch readText(dev + "/name") {
			case "coretemp", "k10temp", "zenpower", "cpu_thermal":
				inputs, _ := filepath.Glob(dev + "/temp*_input")
				for _, input := range inputs {
					check(input)
				}
			}
		}
	}
	return hottest
}

func gpus(ctx context.Context) []GPU {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil
	}
	return parseGPUs(data)
}

func parseGPUs(data []byte) []GPU {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = 5
	var out []GPU
	for {
		row, err := reader.Read()
		if err != nil {
			return out
		}
		util, e1 := strconv.ParseInt(row[1], 10, 64)
		used, e2 := strconv.ParseInt(row[2], 10, 64)
		total, e3 := strconv.ParseInt(row[3], 10, 64)
		temp, e4 := strconv.ParseInt(row[4], 10, 64)
		if e1 == nil && e2 == nil && e3 == nil && e4 == nil {
			out = append(out, GPU{row[0], float64(util) / 100, used << 20, total << 20, float64(temp)})
		}
	}
}
