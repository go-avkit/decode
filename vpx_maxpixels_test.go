// Copyright (c) 2026, go-avkit
// SPDX-License-Identifier: BSD-3-Clause

package decode

import (
	"errors"
	"math"
	"testing"

	avx "github.com/go-avkit/vpx"
	avvp8 "github.com/go-avkit/vpx/vp8"
	avvp9 "github.com/go-avkit/vpx/vp9"
)

// go-avkit/vpx v0.5.9 bounds a frame by default (35651584 pixels). Config.MaxFrameMBs is decode's
// own bound and may be larger, so it is passed down as vpx's MaxPixels: neither wall may be lower
// than the Config says.
func TestVPXMaxPixelsFollowsConfig(t *testing.T) {
	old8, old9 := newVPX8, newVPX9
	defer func() { newVPX8, newVPX9 = old8, old9 }()
	var got8 avvp8.Options
	var got9 avvp9.Options
	newVPX8 = func(o avvp8.Options) (*avvp8.Decoder, error) { got8 = o; return old8(o) }
	newVPX9 = func(o avvp9.Options) (*avvp9.Decoder, error) { got9 = o; return old9(o) }
	for _, tc := range []struct{ mbs, want int }{
		{0, DefaultMaxFrameMBs * 256},
		{1000, 1000 * 256},
		{1 << 18, 1 << 26}, // 8192x8192, above vpx's own default
	} {
		for _, mk := range []func(Config) (*Decoder, error){NewVP8, NewVP9} {
			d, err := mk(Config{MaxFrameMBs: tc.mbs})
			if err != nil {
				t.Fatal(err)
			}
			d.Close()
		}
		if got8.MaxPixels != tc.want || got9.MaxPixels != tc.want {
			t.Errorf("MaxFrameMBs %d: vpx MaxPixels VP8 %d, VP9 %d; want %d", tc.mbs, got8.MaxPixels, got9.MaxPixels, tc.want)
		}
	}
}

// The product saturates; a wrapped negative would read as "no bound" and 0 as the default.
func TestMaxPixelsSaturates(t *testing.T) {
	for _, mbs := range []int{math.MaxInt, math.MaxInt/256 + 1} {
		if got := maxPixels(Config{MaxFrameMBs: mbs}); got != math.MaxInt {
			t.Errorf("MaxFrameMBs %d: maxPixels %d, want %d", mbs, got, math.MaxInt)
		}
	}
	if got, want := maxPixels(Config{MaxFrameMBs: math.MaxInt / 256}), math.MaxInt/256*256; got != want {
		t.Errorf("at the edge: maxPixels %d, want %d", got, want)
	}
}

// A frame go-avkit/vpx refuses as too large is ErrOverLimit here, as one over MaxWidth is.
func TestVPXFrameTooLargeIsOverLimit(t *testing.T) {
	err := classifyVPX(avx.ErrFrameTooLarge)
	if !errors.Is(err, ErrOverLimit) {
		t.Errorf("classifyVPX(ErrFrameTooLarge) = %v, want ErrOverLimit", err)
	}
}
