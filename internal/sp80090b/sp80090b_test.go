package sp80090b

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func lfsr(seed uint64) func() uint64 { // splitmix64: fixed, portable test data
	return func() uint64 {
		seed += 0x9e3779b97f4a7c15
		z := seed
		z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
		z = (z ^ z>>27) * 0x94d049bb133111eb
		return z ^ z>>31
	}
}

func samples() map[string][]byte {
	uniform := make([]byte, MinSamples)
	biased := make([]byte, MinSamples)
	sticky := make([]byte, MinSamples)
	periodic := make([]byte, MinSamples)
	next := lfsr(1)
	for i := range uniform {
		uniform[i] = byte(next() & 1)
		if next()%100 < 30 {
			biased[i] = 1
		}
		if i > 0 {
			sticky[i] = sticky[i-1]
			if next()%100 < 35 {
				sticky[i] ^= 1
			}
		}
		periodic[i] = byte(i / 3 & 1)
		if next()%100 < 5 {
			periodic[i] ^= 1
		}
	}
	return map[string][]byte{"uniform": uniform, "biased": biased, "sticky": sticky, "periodic": periodic}
}

// reference holds the output of NIST's ea_non_iid for samples(), in Assess
// order. Regenerate with NIST_EA_NON_IID set (see TestAgainstNISTTool).
var reference = map[string][10]float64{
	"uniform":  {0.9958454996454573, 0.9124930721079344, 0.9991484761029265, 0.8240792413855974, 0.9380515954160109, 0.9522498821630238, 0.9959014628953916, 0.996923372505005, 0.995569320294283, 0.9976203112788883},
	"biased":   {0.512923630683723, 0.5080107278527861, 0.5146678585923643, 0.32385780732074104, 0.48837230910755197, 0.7825788739793631, 0.5132010463457632, 0.7853023728951322, 0.512933088977801, 0.5129279416751995},
	"sticky":   {0.9952328097700828, 0.3664799164922097, 0.6239556039350199, 0.43619141778757453, 0.607561548159271, 0.8756000947873371, 0.7913772777262313, 0.6188489416554713, 0.6188519288560567, 0.6188568906419832},
	"periodic": {0.9962483487350929, 1, 0.6579880391712598, 0.04269673298762993, 0.09017126933871918, 0.15357824126765857, 1, 0.11246724636370171, 0.08102589352962418, 0.6525090978928874},
}

func check(t *testing.T, bits []byte, want [10]float64) {
	t.Helper()
	got, lowest, err := Assess(context.Background(), bits, nil)
	if err != nil {
		t.Fatal(err)
	}
	minimum := 1.0
	for i, e := range got {
		if d := e.Value - want[i]; d > 1e-6 || d < -1e-6 {
			t.Errorf("%s = %.9f, NIST tool says %.9f", e.Name, e.Value, want[i])
		}
		minimum = min(minimum, want[i])
	}
	if d := lowest - minimum; d > 1e-6 || d < -1e-6 {
		t.Errorf("lowest = %v, want %v", lowest, minimum)
	}
}

func TestEstimatorsMatchRecordedReference(t *testing.T) {
	for name, bits := range samples() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, bits, reference[name])
		})
	}
}

// TestAgainstNISTTool compares directly with NIST's compiled tool. Set
// NIST_EA_NON_IID to its path, and optionally NIST_SAMPLES to a directory of
// binary sample files.
func TestAgainstNISTTool(t *testing.T) {
	tool := os.Getenv("NIST_EA_NON_IID")
	if tool == "" {
		t.Skip("NIST_EA_NON_IID is not set")
	}
	all := samples()
	files, _ := filepath.Glob(filepath.Join(os.Getenv("NIST_SAMPLES"), "*.bin"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all[filepath.Base(f)] = data
	}
	minEntropy := regexp.MustCompile(`min entropy = ([0-9.e+-]+)`)
	for name, bits := range all {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "bits.bin")
			if err := os.WriteFile(file, bits, 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(tool, "-i", "-a", "-v", "-v", file, "1").CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			found := minEntropy.FindAllSubmatch(out, -1)
			if len(found) < 10 {
				t.Fatalf("unexpected output:\n%s", out)
			}
			var want [10]float64
			for i := range want {
				want[i], _ = strconv.ParseFloat(string(found[i][1]), 64)
			}
			t.Logf("%q: %#v", name, want)
			check(t, bits, want)
		})
	}
}

func TestAssessRejectsBadInput(t *testing.T) {
	for name, bits := range map[string][]byte{
		"short": make([]byte, 100),
		"stuck": make([]byte, MinSamples),
	} {
		if _, _, err := Assess(context.Background(), bits, nil); err == nil {
			t.Errorf("%s input was accepted", name)
		}
	}
}

func TestHealthTests(t *testing.T) {
	data := samples()
	if err := NewHealth(DefaultClaim).Add(data["uniform"]); err != nil {
		t.Errorf("uniform data: %v", err)
	}
	if err := NewHealth(DefaultClaim).Add(make([]byte, 200)); err != ErrRepetition {
		t.Errorf("stuck source: got %v", err)
	}
	heavy := make([]byte, 4096)
	for i := range heavy {
		if i%16 == 0 {
			heavy[i] = 1
		}
	}
	if err := NewHealth(DefaultClaim).Add(append([]byte{0}, heavy...)); err != ErrProportion {
		t.Errorf("biased source: got %v", err)
	}
}
