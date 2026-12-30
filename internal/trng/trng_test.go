package trng

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"infnoise-wheel/internal/sp80090b"
)

// faulty wraps the simulator and can be unplugged or stuck.
type faulty struct {
	Device
	unplugged, stuck *atomic.Bool
}

func (f faulty) Exchange(in *[BlockBits]byte) error {
	if f.unplugged.Load() {
		return errors.New("unplugged")
	}
	if err := f.Device.Exchange(in); err != nil {
		return err
	}
	if f.stuck.Load() {
		clear(in[:])
	}
	return nil
}

func start(t *testing.T, open Opener) (m *Manager, unplugged, stuck *atomic.Bool) {
	unplugged, stuck = new(atomic.Bool), new(atomic.Bool)
	m = NewManager(func(k Key) (Device, error) {
		if unplugged.Load() {
			return nil, errors.New("no key")
		}
		d, err := open(k)
		return faulty{d, unplugged, stuck}, err
	}, Key{}, true, func() {})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return m, unplugged, stuck
}

func waitFor(t *testing.T, m *Manager, want State) {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if m.Status().State == want {
			return
		}
	}
	t.Fatalf("state is %+v, want %s", m.Status(), want)
}

func TestFaultsStopOutputAndRecover(t *testing.T) {
	for name, open := range map[string]Opener{"infnoise": OpenSimulated, "truerng": OpenSimulatedTrueRNG} {
		t.Run(name, func(t *testing.T) { t.Parallel(); testFaults(t, open) })
	}
}

func testFaults(t *testing.T, open Opener) {
	m, unplugged, stuck := start(t, open)
	buf := make([]byte, 64)
	if _, err := m.Read(buf); err != ErrUnavailable {
		t.Fatalf("bytes were served before the key proved healthy: %v", err)
	}
	waitFor(t, m, StateHealthy)
	// More than the pool holds, so the read has to wait for fresh bits.
	if _, err := m.Read(make([]byte, poolTarget+1000)); err != nil {
		t.Fatalf("healthy key: %v", err)
	}

	stuck.Store(true)
	waitFor(t, m, StateUnhealthy)
	if _, err := m.Read(buf); err != ErrUnavailable {
		t.Fatalf("a stuck key still served bytes: %v", err)
	}
	stuck.Store(false)
	waitFor(t, m, StateHealthy)

	unplugged.Store(true)
	waitFor(t, m, StateMissing)
	if _, err := m.Read(buf); err != ErrUnavailable {
		t.Fatalf("an unplugged key still served bytes: %v", err)
	}
	unplugged.Store(false)
	waitFor(t, m, StateHealthy)
	if _, err := m.Read(buf); err != nil {
		t.Fatalf("after reconnecting: %v", err)
	}
}

func TestCaptureAndAssess(t *testing.T) {
	m, _, _ := start(t, OpenSimulated)
	waitFor(t, m, StateHealthy)
	bits, key, err := m.Capture(context.Background(), sp80090b.MinSamples, nil)
	if err != nil || key != (Key{KindInfnoise, "SIMULATED"}) {
		t.Fatal(key, err)
	}
	all, lowest, err := sp80090b.Assess(context.Background(), bits, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("lowest %.4f: %+v", lowest, all)
	if lowest < sp80090b.DefaultClaim || lowest > 0.95 {
		t.Errorf("min-entropy of the modelled circuit is %.4f", lowest)
	}
}

func TestCaptureFailsWhenUnplugged(t *testing.T) {
	m, unplugged, _ := start(t, OpenSimulated)
	waitFor(t, m, StateHealthy)
	time.AfterFunc(20*time.Millisecond, func() { unplugged.Store(true) })
	if _, _, err := m.Capture(context.Background(), 1<<30, nil); err == nil {
		t.Fatal("capture survived unplugging")
	}
}
