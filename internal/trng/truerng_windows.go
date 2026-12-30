package trng

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The TrueRNG is a virtual serial port that sends whitened bytes while DTR is set.
// Its baud rate has no effect.

var portsClass = windows.GUID{Data1: 0x4d36e978, Data2: 0xe325, Data3: 0x11ce, Data4: [8]byte{0xbf, 0xc1, 0x08, 0x00, 0x2b, 0xe1, 0x03, 0x18}}

const (
	dcbBinary = 1 << 0
	dcbDTR    = 1 << 4  // DTR_CONTROL_ENABLE
	dcbRTS    = 1 << 12 // RTS_CONTROL_ENABLE
)

type trueRNG struct {
	handle windows.Handle
	name   string
}

// findTrueRNG lists the serial ports that are present and returns the port and
// name of the wanted key. It looks at USB identifiers only and opens no port.
func findTrueRNG(want string) (port, name string, err error) {
	set, err := windows.SetupDiGetClassDevsEx(&portsClass, "", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return "", "", fmt.Errorf("listing serial ports: %w", err)
	}
	defer set.Close()
	for i := 0; ; i++ {
		dev, err := set.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			break
		}
		if err != nil {
			return "", "", fmt.Errorf("listing serial ports: %w", err)
		}
		value, err := set.DeviceRegistryProperty(dev, windows.SPDRP_HARDWAREID)
		if err != nil {
			continue
		}
		ids, _ := value.([]string)
		if !isTrueRNG(ids) {
			continue
		}
		port, err := portName(set, dev)
		if err != nil {
			return "", "", fmt.Errorf("the TrueRNG has no COM port: %w", err)
		}
		instance, err := set.DeviceInstanceID(dev)
		if err != nil {
			return "", "", fmt.Errorf("identifying the TrueRNG: %w", err)
		}
		name := trueRNGName(instance, port)
		if want == "" || strings.EqualFold(want, name) || strings.EqualFold(want, port) {
			return port, name, nil
		}
	}
	return "", "", errNoTrueRNG
}

func portName(set windows.DevInfo, dev *windows.DevInfoData) (string, error) {
	h, err := set.OpenDevRegKey(dev, windows.DICS_FLAG_GLOBAL, 0, windows.DIREG_DEV, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	key := registry.Key(h)
	defer key.Close()
	port, _, err := key.GetStringValue("PortName")
	return port, err
}

func openTrueRNG(want string) (Device, error) {
	port, name, err := findTrueRNG(want)
	if err != nil {
		return nil, err
	}
	return openPort(port, name)
}

func openPort(port, name string) (Device, error) {
	path, err := windows.UTF16PtrFromString(`\\.\` + port)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("opening the TrueRNG on %s (is another program using it?): %w", port, err)
	}
	d := &trueRNG{handle: h, name: name}
	if err := d.configure(); err != nil {
		d.Close()
		return nil, fmt.Errorf("configuring the TrueRNG on %s: %w", port, err)
	}
	return d, nil
}

func (d *trueRNG) configure() error {
	var dcb windows.DCB
	dcb.DCBlength = uint32(unsafe.Sizeof(dcb))
	if err := windows.GetCommState(d.handle, &dcb); err != nil {
		return err
	}
	// No flow control and no special characters: every byte must arrive unchanged.
	dcb.Flags = dcbBinary | dcbDTR | dcbRTS
	dcb.BaudRate, dcb.ByteSize, dcb.Parity, dcb.StopBits = 115200, 8, 0, 0
	if err := windows.SetCommState(d.handle, &dcb); err != nil {
		return err
	}
	if err := windows.SetCommTimeouts(d.handle, &windows.CommTimeouts{ReadTotalTimeoutConstant: ioTimeoutMS, WriteTotalTimeoutConstant: ioTimeoutMS}); err != nil {
		return err
	}
	if err := windows.EscapeCommFunction(d.handle, windows.SETDTR); err != nil {
		return err
	}
	return d.Flush()
}

func (d *trueRNG) Exchange(in *[BlockBits]byte) error {
	var block [BlockBits / 8]byte
	for got := 0; got < len(block); {
		var n uint32
		if err := windows.ReadFile(d.handle, block[got:], &n, nil); err != nil {
			return fmt.Errorf("reading the TrueRNG: %w", err)
		}
		if n == 0 {
			return errors.New("the TrueRNG stopped sending data")
		}
		got += int(n)
	}
	unpack(&block, in)
	return nil
}

// Flush drops what the driver buffered.
func (d *trueRNG) Flush() error {
	return windows.PurgeComm(d.handle, windows.PURGE_RXCLEAR)
}

func (d *trueRNG) Key() Key     { return Key{KindTrueRNG, d.name} }
func (d *trueRNG) Close() error { return windows.CloseHandle(d.handle) }
