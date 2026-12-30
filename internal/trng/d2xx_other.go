//go:build !windows

package trng

import "errors"

// OpenUSB is only available on Windows, through FTDI's D2XX driver.
func OpenUSB(string) (Device, error) {
	return nil, errors.New("the USB key is supported on Windows only")
}
