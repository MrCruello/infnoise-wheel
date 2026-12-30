// Package trng reads random bits from an Infinite Noise or TrueRNG USB key.
package trng

import (
	"context"
	"crypto/sha3"
	"encoding/binary"
	"errors"
	"sync"
	"time"

	"infnoise-wheel/internal/sp80090b"
)

// BlockBits is the number of raw bits produced by one USB exchange.
const BlockBits = 512

// Device is one opened entropy source. Exchange fills in with the next 512 samples:
// the pin states of an Infinite Noise key, or the output bits of a TrueRNG. A
// device that keeps sending while nobody reads also has a Flush method.
type Device interface {
	Exchange(in *[BlockBits]byte) error
	Key() Key
	Close() error
}

type flusher interface{ Flush() error }

// monitor is the health check made for one kind of key.
type monitor interface {
	// block extracts the bits of one exchange into raw and measures them.
	block(in *[BlockBits]byte, raw []byte) error
	// resync is told of a block that is thrown away.
	resync(in *[BlockBits]byte)
	ok() bool
	blockOnTarget() bool
	usableEntropy() int
	entropyPerBit() float64
	seen() uint64 // bits
}

func newMonitor(k Kind) (monitor, *sp80090b.Health) {
	if k == KindTrueRNG {
		return new(trueHealth), sp80090b.NewHealth(trueClaim)
	}
	return newHealth(), sp80090b.NewHealth(sp80090b.DefaultClaim)
}

// Opener opens the entropy source. The serial is empty unless the administrator
// chose a specific key.
type Opener func(want Key) (Device, error)

// State describes the source as a whole.
type State string

const (
	StateMissing   State = "missing"
	StateWarming   State = "warming"
	StateHealthy   State = "healthy"
	StateUnhealthy State = "unhealthy"
)

// Status is a snapshot for the web pages.
type Status struct {
	State         State   `json:"state"`
	Kind          Kind    `json:"kind"` // empty until a key was opened
	Serial        string  `json:"serial"`
	Error         string  `json:"error"`
	EntropyPerBit float64 `json:"entropyPerBit"`
	ExpectedBits  float64 `json:"expectedPerBit"`
	TotalBits     uint64  `json:"totalBits"`
	Failures      int     `json:"failures"`
	Simulated     bool    `json:"simulated"`
}

// ErrUnavailable means that no healthy hardware entropy is available.
var ErrUnavailable = errors.New("trng: no healthy hardware key")

const (
	poolTarget = 4096 // whitened bytes kept ready
	// Bits of entropy absorbed for each 256-bit output. For an Infinite Noise key
	// that is about 1190 raw bits, so even at sp80090b.DefaultClaim per raw bit the
	// input holds more than the 256+64 bits SP 800-90C asks for. For a TrueRNG it
	// is 2048 output bits.
	seedEntropy    = 1024
	idleInterval   = 250 * time.Millisecond
	retryDelay     = 3 * time.Second
	offTargetLimit = 200       // blocks
	warmupLimit    = 5_000_000 // raw bits before a warming key counts as unhealthy
)

type capture struct {
	bits []byte
	want int
	done chan error
	tick func(have, want int)
}

// Manager owns the key: it opens it, watches its health, reconnects it, and
// serves whitened bytes and raw samples.
type Manager struct {
	open      Opener
	simulated bool
	onChange  func()

	mu      sync.Mutex
	want    Key
	reopen  bool
	status  Status
	pool    []byte
	capture *capture
	wake    chan struct{}
	filled  *sync.Cond
}

// NewManager returns a manager. onChange is called, without locks held, whenever
// the state changes.
func NewManager(open Opener, want Key, simulated bool, onChange func()) *Manager {
	m := &Manager{
		open: open, want: want, simulated: simulated, onChange: onChange,
		wake:   make(chan struct{}, 1),
		status: Status{State: StateMissing, Simulated: simulated},
	}
	m.filled = sync.NewCond(&m.mu)
	return m
}

// Status returns the current state.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Select chooses which key to use and reopens the device.
func (m *Manager) Select(want Key) {
	m.mu.Lock()
	if m.want != want {
		m.want, m.reopen = want, true
	}
	m.mu.Unlock()
	m.kick()
}

func (m *Manager) kick() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Read fills p with whitened hardware bytes, or returns ErrUnavailable.
func (m *Manager) Read(p []byte) (int, error) {
	timeout := time.AfterFunc(3*time.Second, m.filled.Broadcast)
	defer timeout.Stop()
	deadline := time.Now().Add(3 * time.Second)
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for n < len(p) {
		if m.status.State != StateHealthy {
			return 0, ErrUnavailable
		}
		if len(m.pool) == 0 {
			if !time.Now().Before(deadline) {
				return 0, ErrUnavailable
			}
			m.kick()
			m.filled.Wait()
			continue
		}
		c := copy(p[n:], m.pool)
		clear(m.pool[:c]) // each byte is used once
		m.pool = m.pool[c:]
		n += c
	}
	m.kick()
	return n, nil
}

// Capture collects n consecutive raw bits, one per byte, without whitening or
// filtering. It returns them with the key they came from.
func (m *Manager) Capture(ctx context.Context, n int, tick func(have, want int)) ([]byte, Key, error) {
	c := &capture{want: n, bits: make([]byte, 0, n+BlockBits), done: make(chan error, 1), tick: tick}
	m.mu.Lock()
	if m.status.State != StateHealthy {
		m.mu.Unlock()
		return nil, Key{}, ErrUnavailable
	}
	if m.capture != nil {
		m.mu.Unlock()
		return nil, Key{}, errors.New("trng: a capture is already running")
	}
	m.capture = c
	key := Key{m.status.Kind, m.status.Serial}
	m.mu.Unlock()
	m.kick()
	select {
	case err := <-c.done:
		if err != nil {
			return nil, Key{}, err
		}
		return c.bits[:n], key, nil
	case <-ctx.Done():
		m.mu.Lock()
		if m.capture == c {
			m.capture = nil
		}
		m.mu.Unlock()
		return nil, Key{}, ctx.Err()
	}
}

// Run drives the key until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	for ctx.Err() == nil {
		m.mu.Lock()
		want := m.want
		m.reopen = false
		m.mu.Unlock()
		dev, err := m.open(want)
		if err == nil {
			err = m.session(ctx, dev)
			dev.Close()
		}
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			m.lose(StateMissing, err)
		}
		m.sleep(ctx, retryDelay)
	}
	m.lose(StateMissing, errors.New("stopped"))
}

func (m *Manager) sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-m.wake:
	case <-ctx.Done():
	}
}

// lose drops every stored byte, so nothing from a doubtful key is ever used.
func (m *Manager) lose(state State, err error) {
	m.mu.Lock()
	changed := m.status.State != state || m.status.Error != err.Error()
	m.status.State, m.status.Error = state, err.Error()
	if state == StateMissing {
		m.status.EntropyPerBit, m.status.TotalBits = 0, 0
	} else {
		m.status.Failures++
	}
	clear(m.pool)
	m.pool = nil
	if m.capture != nil {
		m.capture.done <- err
		m.capture = nil
	}
	m.filled.Broadcast()
	m.mu.Unlock()
	if changed {
		m.onChange()
	}
}

func (m *Manager) setState(state State, h monitor) {
	m.mu.Lock()
	changed := m.status.State != state
	m.status.State = state
	if state != StateUnhealthy {
		m.status.Error = ""
	}
	m.status.EntropyPerBit = h.entropyPerBit()
	m.status.TotalBits = h.seen()
	m.mu.Unlock()
	if changed {
		m.onChange()
	}
}

func (m *Manager) session(ctx context.Context, dev Device) error {
	key := dev.Key()
	h, nist := newMonitor(key.Kind)
	wasOK, offTarget := false, 0 // consecutive blocks off target after the first success
	m.mu.Lock()
	m.status.Kind, m.status.Serial = key.Kind, key.Serial
	m.status.ExpectedBits = expectedEntropy
	if key.Kind == KindTrueRNG {
		m.status.ExpectedBits = trueExpected
	}
	m.mu.Unlock()

	var in [BlockBits]byte
	raw := make([]byte, BlockBits)
	packed := make([]byte, BlockBits/8)
	var chain [32]byte
	var counter uint64
	absorbed := 0
	sponge := sha3.New512()
	failed := false

	for ctx.Err() == nil {
		if err := dev.Exchange(&in); err != nil {
			return err
		}
		fault := h.block(&in, raw)
		if fault == nil {
			fault = nist.Add(raw)
		}
		if fault != nil {
			// Drop everything and make the key prove itself again from zero.
			m.lose(StateUnhealthy, fault)
			h, nist = newMonitor(key.Kind)
			wasOK, offTarget = false, 0
			sponge.Reset()
			absorbed, failed = 0, true
			continue
		}

		ok := h.ok()
		switch {
		case ok:
			wasOK, offTarget, failed = true, 0, false
			m.setState(StateHealthy, h)
		case wasOK && offTarget < offTargetLimit:
			offTarget++ // tolerate a brief dip, without using its bits
		case wasOK || h.seen() > warmupLimit:
			m.lose(StateUnhealthy, errOffTarget)
			h, nist = newMonitor(key.Kind)
			wasOK, offTarget, failed = false, 0, true
			continue
		case !failed:
			m.setState(StateWarming, h)
			continue
		default:
			continue
		}

		m.mu.Lock()
		if c := m.capture; c != nil {
			c.bits = append(c.bits, raw...)
			if c.tick != nil {
				c.tick(min(len(c.bits), c.want), c.want)
			}
			if len(c.bits) >= c.want {
				m.capture = nil
				c.done <- nil
			}
		}
		if ok && h.blockOnTarget() && len(m.pool) < poolTarget {
			clear(packed)
			for i, b := range raw {
				packed[i/8] |= b << (7 - i%8)
			}
			sponge.Write(packed)
			absorbed += h.usableEntropy()
			if absorbed >= seedEntropy {
				// Chain the state, so one weak batch cannot expose the output.
				sponge.Write(chain[:])
				sponge.Write(binary.BigEndian.AppendUint64(nil, counter))
				counter++
				sum := sponge.Sum(nil)
				m.pool = append(m.pool, sum[:32]...)
				copy(chain[:], sum[32:])
				sponge.Reset()
				absorbed = 0
				m.filled.Broadcast()
			}
		}
		idle := len(m.pool) >= poolTarget && m.capture == nil
		reopen := m.reopen
		m.mu.Unlock()
		if reopen {
			return errors.New("switching to another key")
		}
		if idle {
			m.sleep(ctx, idleInterval)
			if f, ok := dev.(flusher); ok {
				if err := f.Flush(); err != nil {
					return err
				}
			}
			// An analogue stage drifts while idle: discard the first block.
			if err := dev.Exchange(&in); err != nil {
				return err
			}
			h.resync(&in)
		}
	}
	return ctx.Err()
}
