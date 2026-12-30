package app

import (
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infnoise-wheel/internal/trng"
)

type fakeSource struct{ status trng.Status }

func (f *fakeSource) Read(p []byte) (int, error) {
	if f.status.State != trng.StateHealthy {
		return 0, trng.ErrUnavailable
	}
	return crand.Read(p)
}
func (f *fakeSource) Status() trng.Status { return f.status }
func (f *fakeSource) Select(trng.Key)     {}
func (f *fakeSource) Capture(_ context.Context, n int, _ func(int, int)) ([]byte, trng.Key, error) {
	b := make([]byte, n)
	crand.Read(b)
	for i := range b {
		b[i] &= 1
	}
	return b, trng.Key{Kind: f.status.Kind, Serial: f.status.Serial}, nil
}

func newApp(t *testing.T, names ...string) (*App, *fakeSource, *time.Time) {
	t.Helper()
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeSource{trng.Status{State: trng.StateHealthy, Kind: trng.KindInfnoise, Serial: "KEY1"}}
	a.SetSource(src)
	clock := time.Now()
	a.now = func() time.Time { return clock }
	if err := a.SetNames(names); err != nil {
		t.Fatal(err)
	}
	return a, src, &clock
}

func TestUniformIsUnbiased(t *testing.T) {
	const n, draws = 7, 70000
	var counts [n]float64
	for range draws {
		i, err := uniform(crand.Reader, n)
		if err != nil {
			t.Fatal(err)
		}
		counts[i]++
	}
	chi := 0.0
	for _, c := range counts {
		chi += (c - draws/n) * (c - draws/n) / (draws / n)
	}
	if chi > 45 { // six degrees of freedom: p is about 5e-8
		t.Errorf("chi-square = %.1f, counts %v", chi, counts)
	}
}

type fixedReader struct{ blocks [][8]byte }

func (r *fixedReader) Read(p []byte) (int, error) {
	if len(r.blocks) == 0 {
		return 0, errors.New("exhausted")
	}
	n := copy(p, r.blocks[0][:])
	r.blocks = r.blocks[1:]
	return n, nil
}

func TestUniformRejectsTheBiasedTail(t *testing.T) {
	high := [8]byte{255, 255, 255, 255, 255, 255, 255, 255}
	got, err := uniform(&fixedReader{[][8]byte{high, {7: 5}}}, 3)
	if err != nil || got != 2 {
		t.Errorf("got %d, %v; want the second value, 5 mod 3 = 2", got, err)
	}
}

func TestWinnerLeavesOnTheNextRound(t *testing.T) {
	a, _, clock := newApp(t, "Ana", "Ana", "Bob")
	s := a.Settings()
	s.AutoRemove = true
	if err := a.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	for left := 3; left > 0; left-- {
		if err := a.Draw(); err != nil {
			t.Fatal(err)
		}
		v := a.Public()
		if v.Spin == nil || len(v.Spin.Entries) != left || len(v.Entries) != left {
			t.Fatalf("round with %d names left: %+v", left, v)
		}
		if len(v.Winners) != 3-left {
			t.Error("the winner is listed before the wheel stops")
		}
		if err := a.Draw(); err != ErrSpinning {
			t.Errorf("second draw while spinning: %v", err)
		}
		*clock = clock.Add(time.Minute)
		if v := a.Public(); v.Spin != nil || len(v.Winners) != 4-left || len(v.Entries) != left {
			t.Fatalf("after the wheel stopped: %+v", v)
		}
	}
	if err := a.Draw(); err != ErrNoNames {
		t.Errorf("empty wheel: %v", err)
	}
}

func TestWinnerStaysWithoutAutoRemove(t *testing.T) {
	a, _, clock := newApp(t, "Solo")
	for range 3 {
		if err := a.Draw(); err != nil {
			t.Fatal(err)
		}
		*clock = clock.Add(time.Minute)
	}
	if v := a.Public(); len(v.Entries) != 1 || len(v.Winners) != 3 {
		t.Errorf("%+v", v)
	}
}

func TestSourceIsRecorded(t *testing.T) {
	a, src, clock := newApp(t, "Ana", "Bob")
	for _, c := range []struct {
		status trng.Status
		want   string
	}{
		{trng.Status{State: trng.StateHealthy}, SourceTRNG},
		{trng.Status{State: trng.StateMissing}, SourceFallback},
		{trng.Status{State: trng.StateUnhealthy}, SourceFallback},
		{trng.Status{State: trng.StateHealthy, Simulated: true}, SourceSimulated},
	} {
		src.status = c.status
		if err := a.Draw(); err != nil {
			t.Fatal(err)
		}
		*clock = clock.Add(time.Minute)
		if got := a.Winners()[0].Source; got != c.want {
			t.Errorf("%+v: source %q, want %q", c.status, got, c.want)
		}
	}
}

func TestStateSurvivesRestart(t *testing.T) {
	a, _, _ := newApp(t, "Ana", "Émile", "Núñez")
	if err := a.Draw(); err != nil {
		t.Fatal(err)
	}
	b, err := Open(filepath.Dir(a.path))
	if err != nil {
		t.Fatal(err)
	}
	b.SetSource(a.src)
	if v := b.Public(); len(v.Entries) != 3 || v.Entries[1].Name != "Émile" || len(v.Winners) != 1 {
		t.Errorf("%+v", v)
	}
}

func TestDamagedStateIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "state.json"), []byte("{oops"), 0o600)
	if _, err := Open(dir); err == nil {
		t.Fatal("a damaged file was accepted")
	}
}

func TestNISTVerdict(t *testing.T) {
	a, src, clock := newApp(t)
	verdict := func() string { return a.Admin().NIST.Verdict }
	if a.Public().NIST != nil {
		t.Error("the assessment is public before the administrator allows it")
	}
	if verdict() != VerdictUntested {
		t.Error(verdict())
	}
	if err := a.StartNIST(context.Background()); err != nil {
		t.Fatal(err)
	}
	for a.Admin().NISTRun != nil {
		time.Sleep(20 * time.Millisecond)
	}
	if verdict() != VerdictPassed {
		t.Fatal(verdict(), a.Admin().NISTError)
	}
	s := a.Settings()
	s.Threshold = 1
	a.SetSettings(s)
	if verdict() != VerdictFailed {
		t.Error("threshold ignored:", verdict())
	}
	s.Threshold = 0.3
	a.SetSettings(s)
	src.status.State = trng.StateMissing
	if verdict() != VerdictInactive {
		t.Error("unplugged key:", verdict())
	}
	src.status = trng.Status{State: trng.StateHealthy, Kind: trng.KindInfnoise, Serial: "KEY2"}
	if verdict() != VerdictOutdated {
		t.Error("another key:", verdict())
	}
	src.status = trng.Status{State: trng.StateHealthy, Kind: trng.KindTrueRNG, Serial: "KEY1"}
	if verdict() != VerdictOutdated {
		t.Error("another type of key:", verdict())
	}
	src.status = trng.Status{State: trng.StateHealthy, Kind: trng.KindInfnoise, Serial: "KEY1"}
	*clock = clock.Add(100 * 24 * time.Hour)
	if verdict() != VerdictOutdated {
		t.Error("old result:", verdict())
	}
	src.status.Simulated = true
	if verdict() != VerdictSimulated {
		t.Error("simulator:", verdict())
	}
}

func TestSettingsValidation(t *testing.T) {
	for want, change := range map[Error]func(*Settings){
		ErrPort:     func(s *Settings) { s.AdminPort = 70000 },
		ErrSamePort: func(s *Settings) { s.AdminPort = s.PublicPort },
		ErrAddress:  func(s *Settings) { s.PublicAddr = "example" },
		ErrBasePath: func(s *Settings) { s.PublicBase = "/a/../b" },
		ErrProxy:    func(s *Settings) { s.TrustedProxies = []string{"nope"} },
		ErrLanguage: func(s *Settings) { s.Language = "de" },
		ErrRange:    func(s *Settings) { s.Threshold = 0 },
	} {
		s := DefaultSettings()
		change(&s)
		if _, err := s.Normalize(); err != want {
			t.Errorf("got %v, want %v", err, want)
		}
	}
	s := DefaultSettings()
	s.PublicBase, s.TrustedProxies = "wheel/", []string{"10.0.0.5", " "}
	s, err := s.Normalize()
	if err != nil || s.PublicBase != "/wheel" || len(s.TrustedProxies) != 1 || s.TrustedProxies[0] != "10.0.0.5/32" {
		t.Errorf("%+v %v", s, err)
	}
}

func TestComputerDrawsCanBeHiddenFromThePublic(t *testing.T) {
	a, src, clock := newApp(t, "Ana", "Bob")
	s := a.Settings()
	s.HideFallback, s.ShowNIST = true, true
	if err := a.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	a.Draw() // with the key
	*clock = clock.Add(time.Minute)
	if v := a.Public(); v.NIST == nil || v.Source != SourceTRNG {
		t.Errorf("a healthy key is still shown: %+v", v)
	}
	src.status.State = trng.StateMissing
	a.Draw() // with the computer
	check := func(when string) {
		t.Helper()
		v := a.Public()
		raw, err := json.Marshal(v)
		if err != nil || strings.Contains(string(raw), "fallback") || strings.Contains(string(raw), "missing") || v.NIST != nil || v.Source != "" {
			t.Errorf("%s: the public can tell: %s", when, raw)
		}
	}
	check("spinning")
	*clock = clock.Add(time.Minute)
	check("stopped")
	w := a.Public().Winners
	if w[0].Source != "" || w[1].Source != SourceTRNG {
		t.Errorf("a computer draw must have no label, a key draw keeps its own: %+v", w)
	}
	if v := a.Admin(); v.Winners[0].Source != SourceFallback || v.Source != SourceFallback || a.Winners()[0].Source != SourceFallback {
		t.Error("the administrator no longer sees the real source")
	}
	src.status = trng.Status{State: trng.StateHealthy, Simulated: true}
	if v := a.Public(); v.Source != SourceSimulated {
		t.Error("simulated draws must stay labelled:", v.Source)
	}
}

func TestRefusedDrawChangesNothing(t *testing.T) {
	a, src, clock := newApp(t, "Ana", "Bob", "Eve")
	s := a.Settings()
	s.RequireKey, s.AutoRemove = true, true
	if err := a.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := a.Draw(); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(time.Minute)
	before, _ := os.ReadFile(a.path)
	src.status.State = trng.StateMissing
	if err := a.Draw(); err != ErrNoTRNG {
		t.Fatalf("got %v", err)
	}
	if after, _ := os.ReadFile(a.path); string(after) != string(before) {
		t.Error("a refused draw changed the saved state")
	}
	if v := a.Public(); v.Source != SourceNone || v.Spin != nil || len(v.Winners) != 1 || len(v.Entries) != 3 {
		t.Errorf("%+v", v)
	}
	src.status.State = trng.StateHealthy
	if err := a.Draw(); err != nil {
		t.Fatal(err)
	}
	if v := a.Public(); len(v.Entries) != 2 {
		t.Errorf("the previous winner should have left: %+v", v.Entries)
	}
}

func TestStateOfVersion1Loads(t *testing.T) {
	dir := t.TempDir()
	old := `{"settings":{"publicAddr":"127.0.0.1","publicPort":8080,"publicBase":"","adminAddr":"127.0.0.1","adminPort":8081,"adminBase":"","trustedProxies":[],
"title":"","language":"auto","autoRemove":true,"spinSeconds":8,"showNist":true,"threshold":0.3,"keySerial":"ABC123"},"passwordHash":"x",
"participants":[{"id":"1","name":"Ana"}],"winners":[{"round":1,"name":"Ana","time":"2026-12-30T00:00:00Z","source":"fallback"}],"round":1,"pendingRemoval":"1",
"nist":{"time":"2026-12-30T00:00:00Z","serial":"ABC123","simulated":false,"samples":1000000,"minEntropy":0.38,"estimates":[]}}`
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(old), 0o600)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := a.Settings()
	if s.KeyType != string(trng.KindAny) || s.HideFallback || s.RequireKey || s.KeySerial != "ABC123" || a.data.NIST.Kind != trng.KindInfnoise {
		t.Errorf("%+v %+v", s, a.data.NIST)
	}
}
