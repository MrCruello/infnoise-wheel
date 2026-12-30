package trng

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

// Test machines have no TrueRNG. This checks the calls to Windows with whatever
// serial ports they do have.
func TestWindowsSerialPorts(t *testing.T) {
	if port, name, err := findTrueRNG(""); err == nil {
		t.Logf("a TrueRNG is plugged in: %s %s", port, name)
	} else if !errors.Is(err, errNoTrueRNG) {
		t.Fatal(err)
	}
	set, err := windows.SetupDiGetClassDevsEx(&portsClass, "", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	defer set.Close()
	for i := 0; ; i++ {
		dev, err := set.EnumDeviceInfo(i)
		if err != nil {
			t.Logf("%d ports, then: %v", i, err)
			if !errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
				t.Error("unexpected end of the list")
			}
			return
		}
		port, err := portName(set, dev)
		if err != nil {
			t.Errorf("name of port %d: %v", i, err)
			continue
		}
		instance, err := set.DeviceInstanceID(dev)
		if err != nil {
			t.Errorf("%s: %v", port, err)
		}
		d, err := openPort(port, port)
		if err != nil {
			t.Logf("%s (%s) not usable here: %v", port, instance, err)
			continue
		}
		var in [BlockBits]byte
		t.Logf("%s (%s) opened and configured; silent port: %v", port, instance, d.Exchange(&in))
		d.Close()
	}
}
