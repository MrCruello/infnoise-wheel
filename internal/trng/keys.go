package trng

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Kind is a model of USB key.
type Kind string

const (
	KindAny      Kind = "auto" // whichever is plugged in, Infinite Noise first
	KindInfnoise Kind = "infnoise"
	KindTrueRNG  Kind = "truerng"
)

// Key identifies one physical key.
type Key struct {
	Kind   Kind
	Serial string
}

var errNoTrueRNG = errors.New("no TrueRNG key is plugged in")

// OpenUSB opens the key that want describes.
func OpenUSB(want Key) (Device, error) {
	return openKey(want, openInfnoise, openTrueRNG)
}

func openKey(want Key, infnoise, truerng func(serial string) (Device, error)) (Device, error) {
	switch want.Kind {
	case KindInfnoise:
		return infnoise(want.Serial)
	case KindTrueRNG:
		return truerng(want.Serial)
	}
	d, first := infnoise(want.Serial)
	if first == nil {
		return d, nil
	}
	d, err := truerng(want.Serial)
	if errors.Is(err, errNoTrueRNG) {
		return nil, fmt.Errorf("%w; %w", first, err)
	}
	return d, err
}

// TrueRNG V1, V2 and V3 share this USB vendor and product.
const trueRNGID = `USB\VID_04D8&PID_F5FE`

func isTrueRNG(hardwareIDs []string) bool {
	for _, id := range hardwareIDs {
		if id = strings.ToUpper(id); id == trueRNGID || strings.HasPrefix(id, trueRNGID+"&") {
			return true
		}
	}
	return false
}

var plainSerial = regexp.MustCompile(`^[A-Za-z0-9]{1,15}$`)

// trueRNGName returns the key's USB serial number. For a key without one, Windows
// makes up an instance ID containing "&"; the COM port then names the key.
func trueRNGName(instanceID, port string) string {
	if s := instanceID[strings.LastIndexByte(instanceID, '\\')+1:]; plainSerial.MatchString(s) {
		return s
	}
	return port
}
