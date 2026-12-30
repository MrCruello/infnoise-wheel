package trng

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// FTDI's D2XX driver, installed by Windows Update when the key is plugged in.
// It is loaded from System32 only.
var (
	ftd2xx         = windows.NewLazySystemDLL("ftd2xx.dll")
	ftCreateList   = ftd2xx.NewProc("FT_CreateDeviceInfoList")
	ftDetail       = ftd2xx.NewProc("FT_GetDeviceInfoDetail")
	ftOpenEx       = ftd2xx.NewProc("FT_OpenEx")
	ftClose        = ftd2xx.NewProc("FT_Close")
	ftSetBaudRate  = ftd2xx.NewProc("FT_SetBaudRate")
	ftSetBitMode   = ftd2xx.NewProc("FT_SetBitMode")
	ftSetTimeouts  = ftd2xx.NewProc("FT_SetTimeouts")
	ftSetLatency   = ftd2xx.NewProc("FT_SetLatencyTimer")
	ftPurge        = ftd2xx.NewProc("FT_Purge")
	ftRead         = ftd2xx.NewProc("FT_Read")
	ftWrite        = ftd2xx.NewProc("FT_Write")
	ftResetDevice  = ftd2xx.NewProc("FT_ResetDevice")
	ftProcs        = []*windows.LazyProc{ftCreateList, ftDetail, ftOpenEx, ftClose, ftSetBaudRate, ftSetBitMode, ftSetTimeouts, ftSetLatency, ftPurge, ftRead, ftWrite, ftResetDevice}
	errNoDriver    = errors.New("the FTDI D2XX driver (ftd2xx.dll) is not installed")
	errNoKey       = errors.New("no Infinite Noise key is plugged in")
	errKeyNotFound = errors.New("the selected key is not plugged in")
)

const (
	ft240x           = 0x04036015 // USB vendor and product of the key's FTDI chip
	openBySerial     = 1
	syncBitBang      = 4
	purgeBoth        = 3
	swen1, swen2     = 2, 0
	outputPins       = 0xff &^ (1<<comp1 | 1<<comp2)
	baudRate         = 30000
	ioTimeoutMS      = 1000
	latencyMS        = 1
	statusOK         = 0
	flagOpened       = 1
	expectedProduct  = "infinite noise"
	serialBufferSize = 16
	nameBufferSize   = 64
)

type d2xx struct {
	handle uintptr
	serial string
	clock  [BlockBits]byte
}

func ft(p *windows.LazyProc, args ...uintptr) error {
	if status, _, _ := p.Call(args...); status != statusOK {
		return fmt.Errorf("%s failed with FTDI status %d", p.Name, status)
	}
	return nil
}

// openInfnoise opens the Infinite Noise key. The same FTDI chip is used in many other
// products, so without an explicit serial it only touches devices that call
// themselves "Infinite Noise".
func openInfnoise(want string) (Device, error) {
	for _, p := range ftProcs {
		if p.Find() != nil {
			return nil, errNoDriver
		}
	}
	var count uint32
	if err := ft(ftCreateList, uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, err
	}
	serial := ""
	var others []string
	for i := range count {
		var flags, kind, id, location uint32
		var handle uintptr
		var sn [serialBufferSize]byte
		var name [nameBufferSize]byte
		if ft(ftDetail, uintptr(i), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&kind)),
			uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&location)), uintptr(unsafe.Pointer(&sn[0])),
			uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&handle))) != nil {
			continue
		}
		if id != ft240x || flags&flagOpened != 0 {
			continue
		}
		s, n := windows.ByteSliceToString(sn[:]), windows.ByteSliceToString(name[:])
		if want != "" && s == want || want == "" && strings.Contains(strings.ToLower(n), expectedProduct) {
			serial = s
			break
		}
		others = append(others, fmt.Sprintf("%q (serial %s)", n, s))
	}
	if serial == "" {
		switch {
		case want != "":
			return nil, errKeyNotFound
		case len(others) > 0:
			return nil, fmt.Errorf("unrecognised FTDI device: %s. If it is your key, enter its serial in the settings", strings.Join(others, ", "))
		}
		return nil, errNoKey
	}

	d := &d2xx{serial: serial}
	arg := append([]byte(serial), 0)
	if err := ft(ftOpenEx, uintptr(unsafe.Pointer(&arg[0])), openBySerial, uintptr(unsafe.Pointer(&d.handle))); err != nil {
		return nil, err
	}
	for i := range d.clock {
		// Close the two switches in turn: each step produces one bit.
		d.clock[i] = 1 << swen1
		if i&1 == 1 {
			d.clock[i] = 1 << swen2
		}
	}
	for _, err := range []error{
		ft(ftResetDevice, d.handle),
		ft(ftSetTimeouts, d.handle, ioTimeoutMS, ioTimeoutMS),
		ft(ftSetLatency, d.handle, latencyMS),
		ft(ftSetBaudRate, d.handle, baudRate),
		ft(ftSetBitMode, d.handle, outputPins, syncBitBang),
		ft(ftPurge, d.handle, purgeBoth),
	} {
		if err != nil {
			d.Close()
			return nil, err
		}
	}
	return d, nil
}

func (d *d2xx) Exchange(in *[BlockBits]byte) error {
	var n uint32
	if err := ft(ftWrite, d.handle, uintptr(unsafe.Pointer(&d.clock[0])), BlockBits, uintptr(unsafe.Pointer(&n))); err != nil {
		return err
	}
	if n != BlockBits {
		return errors.New("USB write timed out")
	}
	if err := ft(ftRead, d.handle, uintptr(unsafe.Pointer(&in[0])), BlockBits, uintptr(unsafe.Pointer(&n))); err != nil {
		return err
	}
	if n != BlockBits {
		return errors.New("USB read timed out")
	}
	return nil
}

func (d *d2xx) Key() Key     { return Key{KindInfnoise, d.serial} }
func (d *d2xx) Close() error { return ft(ftClose, d.handle) }
