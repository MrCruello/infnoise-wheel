//go:build !windows

package trng

import "errors"

var errWindowsOnly = errors.New("USB keys are supported on Windows only")

func openInfnoise(string) (Device, error) { return nil, errWindowsOnly }
func openTrueRNG(string) (Device, error)  { return nil, errWindowsOnly }
