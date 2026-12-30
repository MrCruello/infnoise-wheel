package trng

import (
	crand "crypto/rand"
	"math"
	"math/rand/v2"
	"time"
)

// simulated models the analogue circuit of an Infinite Noise key. It exists for
// development and tests; everything drawn from it is labelled as simulated.
type simulated struct {
	rng *rand.Rand
	a   float64
	odd byte
}

// OpenSimulated is an Opener for the software model.
func OpenSimulated(Key) (Device, error) {
	d := &simulated{rng: rand.New(newStream())}
	d.a = d.rng.Float64()
	return d, nil
}

func (d *simulated) step() byte {
	const k = designK
	d.a = math.Min(1, math.Max(0, d.a)) + (d.rng.Float64()-0.5)/1024
	if d.a > 0.5 {
		d.a = k*d.a - (k - 1)
		return 1
	}
	d.a *= k
	return 0
}

func (d *simulated) Exchange(in *[BlockBits]byte) error {
	time.Sleep(time.Millisecond) // about as fast as the USB key
	for i := 0; i < BlockBits; i += 2 {
		odd, even := d.step(), d.step()
		in[i] = odd << comp1
		in[i+1] = even<<comp2 | odd<<comp1
	}
	return nil
}

func (d *simulated) Key() Key     { return Key{KindInfnoise, "SIMULATED"} }
func (d *simulated) Close() error { return nil }

func newStream() *rand.ChaCha8 {
	var seed [32]byte
	crand.Read(seed[:])
	return rand.NewChaCha8(seed)
}

// simulatedTrue models a TrueRNG, whose output is already whitened.
type simulatedTrue struct{ stream *rand.ChaCha8 }

// OpenSimulatedTrueRNG is an Opener for the software model of a TrueRNG.
func OpenSimulatedTrueRNG(Key) (Device, error) { return simulatedTrue{newStream()}, nil }

func (d simulatedTrue) Exchange(in *[BlockBits]byte) error {
	time.Sleep(time.Millisecond) // about as fast as the USB key
	var block [BlockBits / 8]byte
	d.stream.Read(block[:])
	unpack(&block, in)
	return nil
}

func (d simulatedTrue) Key() Key     { return Key{KindTrueRNG, "SIMULATED"} }
func (d simulatedTrue) Close() error { return nil }
