// analyze computes the numbers Laravel reports, using the method in the README of
// github.com/laravel/laravel-framework-benchmarking-2026 ("5. Read the results"):
//
//   ramp:   non-overlapping 10-second windows from the k6 start time; among full windows
//           with zero HTTP failures (phase=load), the one with the most successful requests,
//           divided by 10. Drops and failed checks in that window are reported beside it.
//   steady/soak: the full window with the most successful requests (earliest on a tie);
//           p50/p95/p99 of that window's http_req_duration (failures included), interpolated
//           at (n-1)*p/100. HTTP failures over the whole run.
//
// Plus, from resources.csv: highest app memory (MB) and CPU (%) over the run.
//
// Usage: analyze <ramp|steady|soak> <results dir>
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type sample struct {
	Metric string `json:"metric"`
	Type   string `json:"type"`
	Data   struct {
		Time  time.Time         `json:"time"`
		Value float64           `json:"value"`
		Tags  map[string]string `json:"tags"`
	} `json:"data"`
}

type window struct {
	ok, failed, checksFailed int
	dropped                  float64
	durations                []float64
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: analyze <ramp|steady|soak> <dir>")
		os.Exit(2)
	}
	profile, dir := os.Args[1], os.Args[2]

	raw, err := os.ReadFile(filepath.Join(dir, "start-utc.txt"))
	must(err)
	start, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(raw)))
	must(err)

	f, err := os.Open(filepath.Join(dir, "samples.json.gz"))
	must(err)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	must(err)

	wins := map[int]*window{}
	get := func(t time.Time) *window {
		i := int(t.Sub(start) / (10 * time.Second))
		if wins[i] == nil {
			wins[i] = &window{}
		}
		return wins[i]
	}
	var totalOK, totalFailed, totalChecksFailed int
	var totalDropped float64
	var last time.Time

	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var s sample
		if json.Unmarshal(sc.Bytes(), &s) != nil || s.Type != "Point" {
			continue
		}
		t := s.Data.Time
		if t.After(last) {
			last = t
		}
		load := s.Data.Tags["phase"] == "load"
		switch s.Metric {
		case "dropped_iterations": // summed without a phase filter
			get(t).dropped += s.Data.Value
			totalDropped += s.Data.Value
		case "http_req_failed":
			if !load {
				continue
			}
			if s.Data.Value == 0 {
				get(t).ok++
				totalOK++
			} else {
				get(t).failed++
				totalFailed++
			}
		case "checks":
			if load && s.Data.Value == 0 {
				get(t).checksFailed++
				totalChecksFailed++
			}
		case "http_req_duration":
			if load {
				w := get(t)
				w.durations = append(w.durations, s.Data.Value)
			}
		}
	}
	must(sc.Err())

	// only full windows: those that end before the last sample
	lastFull := int(last.Sub(start)/(10*time.Second)) - 1
	best := -1
	for i := 0; i <= lastFull; i++ {
		w := wins[i]
		if w == nil {
			continue
		}
		if (profile == "ramp" || profile == "quick") && w.failed > 0 {
			continue
		}
		if best < 0 || w.ok > wins[best].ok {
			best = i
		}
	}

	fmt.Printf("profile: %s\n", profile)
	if best < 0 {
		fmt.Println("no qualifying 10-second window")
	} else {
		w := wins[best]
		off := time.Duration(best*10) * time.Second
		if profile == "ramp" || profile == "quick" {
			fmt.Printf("peak throughput: %.1f req/s  (window starting at %s, zero HTTP failures)\n", float64(w.ok)/10, off)
			fmt.Printf("  in that window: %d failed checks, %.0f dropped arrivals\n", w.checksFailed, w.dropped)
		} else {
			sort.Float64s(w.durations)
			fmt.Printf("successful throughput: %.1f req/s  (busiest window starting at %s)\n", float64(w.ok)/10, off)
			fmt.Printf("latency in that window: p50 %.1f ms, p95 %.1f ms, p99 %.1f ms\n",
				pct(w.durations, 50), pct(w.durations, 95), pct(w.durations, 99))
		}
	}
	fmt.Printf("whole run: %d ok, %d HTTP failures, %d failed checks, %.0f dropped arrivals\n",
		totalOK, totalFailed, totalChecksFailed, totalDropped)

	if mem, cpu, gen, ok := resources(filepath.Join(dir, "resources.csv")); ok {
		fmt.Printf("highest over the run: app memory %.1f MB, app CPU %d%% (of 1 vCPU), VPS-side MySQL + gzip edge CPU %d%%\n", mem, cpu, gen)
	}
}

// percentile interpolated at zero-based position (n-1)*p/100
func pct(v []float64, p float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	pos := float64(len(v)-1) * p / 100
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return v[lo] + (v[hi]-v[lo])*(pos-float64(lo))
}

func resources(path string) (mem float64, cpu, gen int, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) < 2 {
		return
	}
	for _, r := range rows[1:] {
		if m, err := strconv.ParseFloat(r[1], 64); err == nil && m > mem {
			mem = m
		}
		if c, err := strconv.Atoi(r[2]); err == nil && c > cpu {
			cpu = c
		}
		if g, err := strconv.Atoi(r[3]); err == nil && g > gen {
			gen = g
		}
	}
	return mem, cpu, gen, true
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
