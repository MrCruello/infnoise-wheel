//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
)

var errWindowsOnly = errors.New("the service is available on Windows only")

func isService() bool              { return false }
func runService(options) error     { return errWindowsOnly }
func installService(options) error { return errWindowsOnly }
func uninstallService() error      { return errWindowsOnly }
func startService() error          { return errWindowsOnly }
func stopService() error           { return errWindowsOnly }
func pauseIfOwnWindow()            {}
func installedDir() string         { return consoleDir() }

func consoleDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "InfnoiseWheel")
}
