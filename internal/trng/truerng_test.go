package trng

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"

	"infnoise-wheel/internal/sp80090b"
)

// feed runs the checks a session runs, until one fails or n blocks passed.
func feed(n int, next func() byte) (ok bool, err error) {
	h, nist := newMonitor(KindTrueRNG)
	raw := make([]byte, BlockBits)
	for range n {
		var block [BlockBits / 8]byte
		for i := range block {
			block[i] = next()
		}
		var in [BlockBits]byte
		unpack(&block, &in)
		if err := h.block(&in, raw); err != nil {
			return false, err
		}
		if err := nist.Add(raw); err != nil {
			return false, err
		}
	}
	return h.ok(), nil
}

func TestTrueRNGHealth(t *testing.T) {
	const blocks = 4 * trueWindow / (BlockBits / 8)
	rng := rand.New(rand.NewChaCha8([32]byte{1}))
	random := func() byte { return byte(rng.Uint32()) }
	if ok, err := feed(blocks, random); !ok || err != nil {
		t.Errorf("good key: %v %v", ok, err)
	}
	if ok, _ := feed(trueWindow/(BlockBits/8)-1, random); ok {
		t.Error("the key was trusted before a full window was measured")
	}
	if _, err := feed(blocks, func() byte { return 0 }); err == nil {
		t.Error("a stuck key passed")
	}
	i := 0
	var pattern [BlockBits / 8]byte
	for j := range pattern {
		pattern[j] = random()
	}
	if _, err := feed(blocks, func() byte { i++; return pattern[i%len(pattern)] }); !errors.Is(err, errRepeated) {
		t.Errorf("repeating key: %v", err)
	}
	if ok, err := feed(blocks, func() byte { // 58% ones
		var b byte
		for range 8 {
			b <<= 1
			if rng.Float64() < 0.58 {
				b |= 1
			}
		}
		return b
	}); ok && err == nil {
		t.Error("a biased key passed")
	}
	if ok, err := feed(blocks, func() byte { return random() & 0x7f }); ok && err == nil {
		t.Error("a key with one dead bit passed")
	}
}

func TestTrueRNGCapture(t *testing.T) {
	m, _, _ := start(t, OpenSimulatedTrueRNG)
	waitFor(t, m, StateHealthy)
	bits, key, err := m.Capture(context.Background(), sp80090b.MinSamples, nil)
	if err != nil || key.Kind != KindTrueRNG {
		t.Fatal(key, err)
	}
	_, lowest, err := sp80090b.Assess(context.Background(), bits, nil)
	if err != nil || lowest < 0.7 {
		t.Fatal(lowest, err)
	}
	t.Logf("lowest estimate of ideal bits: %.4f", lowest)
}

func TestTrueRNGIdentity(t *testing.T) {
	for id, want := range map[string]bool{
		`USB\VID_04D8&PID_F5FE&REV_0100`: true,
		`usb\vid_04d8&pid_f5fe`:          true,
		`USB\VID_04D8&PID_F5FF`:          false,
		`USB\VID_04D8&PID_F5FE1`:         false,
		`ACPI\PNP0501`:                   false,
	} {
		if isTrueRNG([]string{id}) != want {
			t.Errorf("%s: want %v", id, want)
		}
	}
	for id, want := range map[string]string{
		`USB\VID_04D8&PID_F5FE\5&2A1B3C&0&2`:           "COM5",
		`USB\VID_04D8&PID_F5FE\A1234`:                  "A1234",
		`USB\VID_04D8&PID_F5FE\ABCDEFGHIJKLMNOPQRSTUV`: "COM5",
	} {
		if got := trueRNGName(id, "COM5"); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

func TestKeyChoice(t *testing.T) {
	inf := func(string) (Device, error) { return OpenSimulated(Key{}) }
	tru := func(string) (Device, error) { return OpenSimulatedTrueRNG(Key{}) }
	noInf := func(string) (Device, error) { return nil, errors.New("no Infinite Noise") }
	noTru := func(string) (Device, error) { return nil, errNoTrueRNG }
	for _, c := range []struct {
		want     Kind
		inf, tru func(string) (Device, error)
		got      Kind
	}{
		{KindAny, inf, tru, KindInfnoise},
		{KindAny, noInf, tru, KindTrueRNG},
		{KindAny, noInf, noTru, ""},
		{KindTrueRNG, inf, tru, KindTrueRNG},
		{KindTrueRNG, inf, noTru, ""},
		{KindInfnoise, noInf, tru, ""},
	} {
		d, err := openKey(Key{Kind: c.want}, c.inf, c.tru)
		if got := func() Kind {
			if err != nil {
				return ""
			}
			return d.Key().Kind
		}(); got != c.got {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}
