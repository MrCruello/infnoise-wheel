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

func start(t *testing.T) (m *Manager, unplugged, stuck *atomic.Bool) {
	unplugged, stuck = new(atomic.Bool), new(atomic.Bool)
	m = NewManager(func(s string) (Device, error) {
		if unplugged.Load() {
			return nil, errors.New("no key")
		}
		d, err := OpenSimulated(s)
		return faulty{d, unplugged, stuck}, err
	}, "", true, func() {})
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
	m, unplugged, stuck := start(t)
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
	m, _, _ := start(t)
	waitFor(t, m, StateHealthy)
	bits, serial, err := m.Capture(context.Background(), sp80090b.MinSamples, nil)
	if err != nil || serial != "SIMULATED" {
		t.Fatal(serial, err)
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
	m, unplugged, _ := start(t)
	waitFor(t, m, StateHealthy)
	time.AfterFunc(20*time.Millisecond, func() { unplugged.Store(true) })
	if _, _, err := m.Capture(context.Background(), 1<<30, nil); err == nil {
		t.Fatal("capture survived unplugging")
	}
}
