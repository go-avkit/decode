// Copyright (c) 2026, go-avkit
// SPDX-License-Identifier: BSD-3-Clause

package decode

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestVPXPerfFloor is the performance floor of M0 (docs/design/vpx-decoder.md): on the crowd_run
// 1080p50 clips, VP9 one tile and VP8 decode a frame in at most 7645 and 5275 us on one thread, two
// threads take at most 0.8 of one, and four threads are no slower than 1.05 times govpx's (VP9
// four tiles 2745 us, VP9 one tile 3448 us, VP8 3601 us per frame). It runs only on a quiet,
// dedicated machine: VPX_FLOOR_DIR names the directory holding crowd-vp8.ivf, crowd-vp9-1tile.ivf
// and crowd-vp9-4tile.ivf. Rounds are interleaved and the best of them is kept; a machine whose
// one-minute load is above 8 skips the test, which then says so.
func TestVPXPerfFloor(t *testing.T) {
	dir := os.Getenv("VPX_FLOOR_DIR")
	if dir == "" {
		t.Skip("VPX_FLOOR_DIR is not set: the performance floor was NOT measured")
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			if l, err := strconv.ParseFloat(f[0], 64); err == nil && l > 8 {
				t.Skipf("one-minute load %.1f is above 8: not measured", l)
			}
		}
	}
	rounds := 5
	if s := os.Getenv("VPX_FLOOR_ROUNDS"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			t.Fatalf("VPX_FLOOR_ROUNDS %q", s)
		}
		rounds = n
	}
	for _, c := range []struct {
		file     string
		vp8      bool
		t1max    float64 // us per frame, 0 for no bound
		govpxT4  float64
		checkT2x bool
	}{
		{"crowd-vp9-1tile.ivf", false, 7645, 3448, true},
		{"crowd-vp9-4tile.ivf", false, 0, 2745, true},
		{"crowd-vp8.ivf", true, 5275, 3601, true},
	} {
		t.Run(c.file, func(t *testing.T) {
			path := filepath.Join(dir, c.file)
			samples, err := libvpxSamples(path)
			if err != nil {
				t.Fatal(err)
			}
			best := map[int]float64{}
			for r := 0; r < rounds; r++ {
				for _, n := range []int{1, 2, 4} {
					us := decodeMicrosPerFrame(t, samples, c.vp8, n)
					if b, ok := best[n]; !ok || us < b {
						best[n] = us
					}
				}
			}
			t.Logf("%s: t1 %.0f us, t2 %.0f us, t4 %.0f us per frame (best of %d)", c.file, best[1], best[2], best[4], rounds)
			if c.t1max > 0 && best[1] > c.t1max {
				t.Errorf("t1 %.0f us is above %.0f us", best[1], c.t1max)
			}
			if c.checkT2x && best[2] > 0.8*best[1] {
				t.Errorf("t2 %.0f us is above 0.8 x t1 (%.0f us)", best[2], 0.8*best[1])
			}
			if best[4] > c.govpxT4*1.05 {
				t.Errorf("t4 %.0f us is above govpx's %.0f us x 1.05", best[4], c.govpxT4)
			}
		})
	}
}

// decodeMicrosPerFrame decodes every sample once with n threads (Threads 1 is the serial decoder),
// giving each picture back, and returns the microseconds per picture.
func decodeMicrosPerFrame(t *testing.T, samples [][]byte, vp8 bool, n int) float64 {
	mk := NewVP9
	if vp8 {
		mk = NewVP8
	}
	d, err := mk(Config{Threads: n})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	pictures := 0
	start := time.Now()
	for i, s := range samples {
		frames, err := d.DecodeSample(s, int64(i))
		if err != nil {
			t.Fatalf("sample %d: %v", i, err)
		}
		pictures += len(frames)
		for _, f := range frames {
			d.Recycle(f)
		}
	}
	el := time.Since(start)
	if pictures == 0 {
		t.Fatal("no picture")
	}
	return float64(el.Microseconds()) / float64(pictures)
}
