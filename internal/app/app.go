// Package app holds the state of the wheel: names, draws, settings and the
// entropy assessment.
package app

import (
	"context"
	crand "crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"path/filepath"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"infnoise-wheel/internal/sp80090b"
	"infnoise-wheel/internal/trng"
)

const (
	maxEntries    = 2000
	maxNameLength = 100
	nistMaxAge    = 90 * 24 * time.Hour
)

// Source is the hardware generator.
type Source interface {
	io.Reader
	Status() trng.Status
	Capture(ctx context.Context, n int, tick func(have, want int)) ([]byte, string, error)
	SetSerial(string)
}

// Spin tells every screen how to animate a draw whose result is already known.
type Spin struct {
	Round      int     `json:"round"`
	Entries    []Entry `json:"entries"`
	Winner     int     `json:"winner"` // index in Entries
	Offset     float64 `json:"offset"` // where the pointer lands inside the slice, 0 to 1
	DurationMS int64   `json:"durationMs"`
	ElapsedMS  int64   `json:"elapsedMs"`
	Source     string  `json:"source"`

	start time.Time
}

// App is safe for concurrent use.
type App struct {
	path string
	src  Source
	now  func() time.Time

	mu        sync.Mutex
	data      data
	spin      *Spin
	nist      *nistRun
	nistError string
	subs      map[chan struct{}]struct{}
}

type nistRun struct {
	stage       string // "collect" or "analyse"
	done, total int
}

// Open loads the state kept in dir.
func Open(dir string) (*App, error) {
	path := filepath.Join(dir, "state.json")
	d, err := load(path)
	if err != nil {
		return nil, err
	}
	return &App{path: path, data: d, now: time.Now, subs: map[chan struct{}]struct{}{}}, nil
}

// SetSource attaches the generator. Call it before serving.
func (a *App) SetSource(s Source) { a.src = s }

// Subscribe returns a channel that receives a value after each change.
func (a *App) Subscribe() (<-chan struct{}, func()) {
	c := make(chan struct{}, 1)
	a.mu.Lock()
	a.subs[c] = struct{}{}
	a.mu.Unlock()
	return c, func() {
		a.mu.Lock()
		delete(a.subs, c)
		a.mu.Unlock()
	}
}

// Notify wakes every subscriber.
func (a *App) Notify() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.notifyLocked()
}

func (a *App) notifyLocked() {
	for c := range a.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// updateLocked applies f to a copy and keeps it only once it is on disk.
func (a *App) updateLocked(f func(*data) error) error {
	d := a.data
	d.Participants = slices.Clone(d.Participants)
	d.Winners = slices.Clone(d.Winners)
	if err := f(&d); err != nil {
		return err
	}
	if err := save(a.path, d); err != nil {
		return err
	}
	a.data = d
	a.notifyLocked()
	return nil
}

func (a *App) update(f func(*data) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.updateLocked(f)
}

// Settings returns the current settings.
func (a *App) Settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.Settings
}

// SetSettings validates and stores s.
func (a *App) SetSettings(s Settings) error {
	s, err := s.Normalize()
	if err != nil {
		return err
	}
	if err := a.update(func(d *data) error { d.Settings = s; return nil }); err != nil {
		return err
	}
	if a.src != nil {
		a.src.SetSerial(s.KeySerial)
	}
	return nil
}

// PasswordHash returns the stored administrator password hash.
func (a *App) PasswordHash() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.data.PasswordHash
}

// SetPasswordHash stores a new hash. An empty hash reopens first-run setup.
func (a *App) SetPasswordHash(h string) error {
	return a.update(func(d *data) error { d.PasswordHash = h; return nil })
}

func (a *App) spinningLocked() bool {
	return a.spin != nil && a.now().Before(a.spin.start.Add(time.Duration(a.spin.DurationMS)*time.Millisecond))
}

// SetNames replaces the list. Entries whose name is unchanged keep their
// identity, so a pending removal still applies to the right one.
func (a *App) SetNames(names []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.spinningLocked() {
		return ErrSpinning
	}
	return a.updateLocked(func(d *data) error {
		known := map[string][]string{}
		for _, e := range d.Participants {
			known[e.Name] = append(known[e.Name], e.ID)
		}
		list := []Entry{}
		for _, n := range names {
			if n = cleanText(n); n == "" {
				continue
			}
			if utf8.RuneCountInString(n) > maxNameLength {
				return ErrTooLong
			}
			e := Entry{Name: n}
			if ids := known[n]; len(ids) > 0 {
				e.ID, known[n] = ids[0], ids[1:]
			} else {
				e.ID = crand.Text()
			}
			list = append(list, e)
		}
		if len(list) > maxEntries {
			return ErrTooMany
		}
		d.Participants = list
		return nil
	})
}

// ClearWinners empties the winners list and restarts the round count.
func (a *App) ClearWinners() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.spinningLocked() {
		return ErrSpinning
	}
	a.spin = nil
	return a.updateLocked(func(d *data) error {
		d.Winners, d.Round, d.PendingRemoval = nil, 0, ""
		return nil
	})
}

// Winners returns every winner, newest first.
func (a *App) Winners() []Winner {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.data.Winners)
}

// uniform returns an unbiased integer in [0, n) by rejection sampling.
func uniform(r io.Reader, n int) (int, error) {
	bound := uint64(n)
	limit := ^uint64(0) - ^uint64(0)%bound // a multiple of bound
	for {
		var b [8]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		if v := binary.BigEndian.Uint64(b[:]); v < limit {
			return int(v % bound), nil
		}
	}
}

// Draw picks a winner and starts the animation.
func (a *App) Draw() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.spinningLocked() {
		return ErrSpinning
	}
	if id := a.data.PendingRemoval; id != "" && a.data.Settings.AutoRemove {
		err := a.updateLocked(func(d *data) error {
			d.Participants = slices.DeleteFunc(d.Participants, func(e Entry) bool { return e.ID == id })
			d.PendingRemoval = ""
			return nil
		})
		if err != nil {
			return err
		}
	}
	entries := slices.Clone(a.data.Participants)
	if len(entries) == 0 {
		return ErrNoNames
	}

	source := SourceTRNG
	if a.src.Status().Simulated {
		source = SourceSimulated
	}
	winner, err := uniform(a.src, len(entries))
	if err != nil {
		log.Printf("hardware generator unavailable (%v): drawing with the operating system generator", err)
		source = SourceFallback
		if winner, err = uniform(crand.Reader, len(entries)); err != nil {
			return err
		}
	}
	// Only cosmetic: it does not affect who wins.
	spot, err := uniform(crand.Reader, 1000)
	if err != nil {
		return err
	}

	now := a.now()
	duration := time.Duration(a.data.Settings.SpinSeconds) * time.Second
	err = a.updateLocked(func(d *data) error {
		d.Round++
		d.PendingRemoval = entries[winner].ID
		d.Winners = slices.Insert(d.Winners, 0, Winner{Round: d.Round, Name: entries[winner].Name, Time: now.UTC(), Source: source})
		return nil
	})
	if err != nil {
		return err
	}
	a.spin = &Spin{
		Round: a.data.Round, Entries: entries, Winner: winner, Offset: 0.15 + 0.7*float64(spot)/1000,
		DurationMS: duration.Milliseconds(), Source: source, start: now,
	}
	a.notifyLocked()
	time.AfterFunc(duration+20*time.Millisecond, a.Notify)
	return nil
}

// StartNIST collects raw bits and assesses them in the background.
func (a *App) StartNIST(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.nist != nil {
		return ErrNISTActive
	}
	status := a.src.Status()
	if status.State != trng.StateHealthy {
		return ErrNoKey
	}
	a.nist, a.nistError = &nistRun{stage: "collect", total: 100}, ""
	a.notifyLocked()
	go a.runNIST(ctx, status.Simulated)
	return nil
}

func (a *App) progress(stage string, done, total int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.nist != nil && (a.nist.stage != stage || a.nist.done != done) {
		a.nist.stage, a.nist.done, a.nist.total = stage, done, total
		a.notifyLocked()
	}
}

func (a *App) runNIST(ctx context.Context, simulated bool) {
	result, err := func() (*NISTResult, error) {
		// The callback runs inside the generator's lock, so hand it over.
		percent := make(chan int, 1)
		defer close(percent)
		go func() {
			for p := range percent {
				a.progress("collect", p, 100)
			}
		}()
		last := -1
		bits, serial, err := a.src.Capture(ctx, sp80090b.MinSamples, func(have, want int) {
			if p := have * 100 / want; p != last {
				select {
				case percent <- p:
					last = p
				default:
				}
			}
		})
		if err != nil {
			return nil, err
		}
		a.progress("analyse", 0, 10)
		estimates, lowest, err := sp80090b.Assess(ctx, bits, func(done, total int) { a.progress("analyse", done, total) })
		if err != nil {
			return nil, err
		}
		return &NISTResult{
			Time: a.now().UTC(), Serial: serial, Simulated: simulated,
			Samples: len(bits), MinEntropy: lowest, Estimates: estimates,
		}, nil
	}()

	a.mu.Lock()
	defer a.mu.Unlock()
	a.nist = nil
	if err == nil {
		err = a.updateLocked(func(d *data) error { d.NIST = result; return nil })
	}
	if err != nil {
		// A failed run also withdraws the previous result.
		a.nistError = err.Error()
		log.Printf("entropy assessment failed: %v", err)
		if !errors.Is(err, context.Canceled) {
			if err := a.updateLocked(func(d *data) error { d.NIST = nil; return nil }); err != nil {
				log.Printf("saving state: %v", err)
			}
		}
		a.notifyLocked()
	}
}

// NISTView is what the pages show about the assessment.
type NISTView struct {
	Verdict   string      `json:"verdict"`
	Threshold float64     `json:"threshold"`
	Result    *NISTResult `json:"result"`
}

// Verdicts. Only "passed" is good news: every doubt has its own verdict.
const (
	VerdictPassed    = "passed"
	VerdictFailed    = "failed"
	VerdictUntested  = "untested"
	VerdictSimulated = "simulated"
	VerdictInactive  = "inactive" // no healthy key right now
	VerdictOutdated  = "outdated" // another key, or too long ago
)

func (a *App) nistViewLocked(status trng.Status) NISTView {
	r := a.data.NIST
	v := NISTView{Threshold: a.data.Settings.Threshold, Result: r}
	switch {
	case status.Simulated || r != nil && r.Simulated:
		v.Verdict = VerdictSimulated
	case r == nil:
		v.Verdict = VerdictUntested
	case status.State != trng.StateHealthy:
		v.Verdict = VerdictInactive
	case r.Serial != status.Serial || a.now().Sub(r.Time) > nistMaxAge:
		v.Verdict = VerdictOutdated
	case r.MinEntropy >= v.Threshold:
		v.Verdict = VerdictPassed
	default:
		v.Verdict = VerdictFailed
	}
	return v
}

// PublicView is everything the public page may know.
type PublicView struct {
	Title    string     `json:"title"`
	Language string     `json:"language"`
	Entries  []Entry    `json:"entries"`
	Winners  []Winner   `json:"winners"`
	Spin     *Spin      `json:"spin"`
	Source   string     `json:"source"` // what the next draw would use
	NIST     *NISTView  `json:"nist"`
	Key      trng.State `json:"key"`
}

// AdminView adds what only the administrator sees.
type AdminView struct {
	PublicView
	Settings  Settings    `json:"settings"`
	Status    trng.Status `json:"status"`
	NISTRun   *RunView    `json:"nistRun"`
	NISTError string      `json:"nistError"`
	Pending   string      `json:"pendingRemoval"`
}

// RunView is the progress of an assessment.
type RunView struct {
	Stage string `json:"stage"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

func (a *App) publicLocked(status trng.Status) PublicView {
	d := &a.data
	v := PublicView{
		Title: d.Settings.Title, Language: d.Settings.Language, Key: status.State,
		Entries: append([]Entry{}, d.Participants...), Winners: append([]Winner{}, d.Winners...),
	}
	switch {
	case status.Simulated:
		v.Source = SourceSimulated
	case status.State == trng.StateHealthy:
		v.Source = SourceTRNG
	default:
		v.Source = SourceFallback
	}
	if a.spinningLocked() {
		s := *a.spin
		s.ElapsedMS = a.now().Sub(s.start).Milliseconds()
		v.Spin = &s
		v.Winners = v.Winners[1:] // announced when the wheel stops
	}
	return v
}

// Public returns the public view.
func (a *App) Public() PublicView {
	status := a.src.Status()
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.publicLocked(status)
	if a.data.Settings.ShowNIST {
		n := a.nistViewLocked(status)
		v.NIST = &n
	}
	return v
}

// Admin returns the administrator's view.
func (a *App) Admin() AdminView {
	status := a.src.Status()
	a.mu.Lock()
	defer a.mu.Unlock()
	v := AdminView{PublicView: a.publicLocked(status), Settings: a.data.Settings, Status: status, NISTError: a.nistError}
	n := a.nistViewLocked(status)
	v.NIST = &n
	if a.nist != nil {
		v.NISTRun = &RunView{a.nist.stage, a.nist.done, a.nist.total}
	}
	if a.data.Settings.AutoRemove && v.Spin == nil {
		v.Pending = a.data.PendingRemoval
	}
	return v
}
