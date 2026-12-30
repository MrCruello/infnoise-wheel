package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"infnoise-wheel/internal/app"
)

const (
	serviceName    = "InfnoiseWheel"
	serviceDisplay = "Infnoise Wheel of Fortune"
	// A built-in account with few rights: the service faces the network.
	serviceAccount = `NT AUTHORITY\LocalService`
)

func isService() bool {
	is, err := svc.IsWindowsService()
	return err == nil && is
}

func knownFolder(id *windows.KNOWNFOLDERID) string {
	p, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return "."
	}
	return filepath.Join(p, serviceName)
}

func consoleDir() string   { return knownFolder(windows.FOLDERID_LocalAppData) }
func installedDir() string { return knownFolder(windows.FOLDERID_ProgramData) }

type service struct{ o options }

func runService(o options) error {
	if o.dir == "" {
		o.dir = installedDir()
	}
	f, err := logToFile(o.dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return svc.Run(serviceName, &service{o})
}

func (s *service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- run(ctx, s.o, func(app.Settings, string) { close(ready) })
	}()
	for {
		select {
		case <-ready:
			ready = nil
			log.Printf("service started, version %s", version)
			status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
		case err := <-done:
			if err != nil {
				log.Printf("stopped: %v", err)
				return true, 1
			}
			return false, 0
		case r := <-requests:
			switch r.Cmd {
			case svc.Interrogate:
				status <- r.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
			}
		}
	}
}

func withManager(f func(*mgr.Mgr) error) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New(`this needs administrator rights: open Terminal with "Run as administrator" and try again`)
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	return f(m)
}

func withService(f func(*mgr.Service) error) error {
	return withManager(func(m *mgr.Mgr) error {
		s, err := m.OpenService(serviceName)
		if err != nil {
			return fmt.Errorf("the service is not installed: %w", err)
		}
		defer s.Close()
		return f(s)
	})
}

func await(s *mgr.Service, want svc.State) error {
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == want {
			return nil
		}
		if want == svc.Running && st.State == svc.Stopped {
			return fmt.Errorf("the service stopped right away; see %s", filepath.Join(installedDir(), "wheel.log"))
		}
	}
	return errors.New("the service did not respond in time")
}

func startService() error {
	return withService(func(s *mgr.Service) error {
		if err := s.Start(); err != nil {
			return err
		}
		return await(s, svc.Running)
	})
}

func stopIfRunning(s *mgr.Service) error {
	st, err := s.Query()
	if err != nil || st.State == svc.Stopped {
		return err
	}
	if _, err := s.Control(svc.Stop); err != nil {
		return err
	}
	return await(s, svc.Stopped)
}

func stopService() error { return withService(stopIfRunning) }

// installService copies the program to Program Files, where the service account
// can read it and ordinary users cannot replace it.
func installService(o options) error {
	return withManager(func(m *mgr.Mgr) error {
		if o.simulate || o.simulateTrue {
			return errors.New("the simulated generator cannot be installed as a service")
		}
		if o.dir != "" {
			return errors.New("the service always keeps its data in " + installedDir())
		}
		o.dir = installedDir()

		s, err := m.OpenService(serviceName)
		if err == nil {
			defer s.Close()
			if err := stopIfRunning(s); err != nil {
				return err
			}
		}
		program := filepath.Join(knownFolder(windows.FOLDERID_ProgramFiles), "wheel.exe")
		if err := copySelf(program); err != nil {
			return err
		}
		if err := os.MkdirAll(o.dir, 0o700); err != nil {
			return err
		}
		if err := protect(o.dir); err != nil {
			return err
		}
		if _, err := configure(o); err != nil {
			return err
		}
		if s == nil {
			s, err = m.CreateService(serviceName, program, mgr.Config{
				DisplayName: serviceDisplay, Description: "Serves the wheel of fortune drawn by an Infinite Noise TRNG.",
				StartType: mgr.StartAutomatic, ServiceStartName: serviceAccount,
			}, "run")
			if err != nil {
				return err
			}
			defer s.Close()
		}
		restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 10 * time.Second}
		if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, 24*60*60); err != nil {
			return err
		}
		if err := s.Start(); err != nil {
			return err
		}
		if err := await(s, svc.Running); err != nil {
			return err
		}
		a, err := app.Open(o.dir)
		if err != nil {
			return err
		}
		c := a.Settings()
		fmt.Printf("The service is running.\n\nPublic wheel:    http://%s:%d/\nAdministration:  http://%s:%d/\n", c.PublicAddr, c.PublicPort, c.AdminAddr, c.AdminPort)
		if code := setupCode(o.dir); code != "" {
			fmt.Printf("Setup code:      %s\n", code)
		}
		return nil
	})
}

func uninstallService() error {
	return withService(func(s *mgr.Service) error {
		if err := stopIfRunning(s); err != nil {
			return err
		}
		if err := s.Delete(); err != nil {
			return err
		}
		program := filepath.Join(knownFolder(windows.FOLDERID_ProgramFiles), "wheel.exe")
		if self, err := os.Executable(); err == nil && !strings.EqualFold(self, program) {
			if err := os.Remove(program); err != nil {
				fmt.Println("Could not delete", program+":", err)
			}
		}
		fmt.Println("The service is removed. Your data is still in", installedDir())
		return nil
	})
}

func copySelf(target string) error {
	self, err := os.Executable()
	if err != nil || strings.EqualFold(self, target) {
		return err
	}
	in, err := os.Open(self)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// protect limits dir to administrators, the system and the service account. By
// default every user of the computer can read ProgramData.
func protect(dir string) error {
	icacls := filepath.Join(os.Getenv("SystemRoot"), "System32", "icacls.exe")
	const system, admins, local = "*S-1-5-18", "*S-1-5-32-544", "*S-1-5-19"
	for _, args := range [][]string{
		{dir, "/setowner", admins, "/T", "/Q"},
		{dir, "/inheritance:r", "/grant:r", system + ":(OI)(CI)F", admins + ":(OI)(CI)F", local + ":(OI)(CI)M", "/Q"},
	} {
		if out, err := exec.Command(icacls, args...).CombinedOutput(); err != nil {
			return fmt.Errorf("protecting %s: %w: %s", dir, err, out)
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) == 0 {
		return err
	}
	if out, err := exec.Command(icacls, filepath.Join(dir, "*"), "/reset", "/T", "/Q").CombinedOutput(); err != nil {
		return fmt.Errorf("protecting %s: %w: %s", dir, err, out)
	}
	return nil
}

// pauseIfOwnWindow keeps an error readable when the program was started with a
// double click, because its window closes with it.
func pauseIfOwnWindow() {
	var pid [2]uint32
	n, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pid[0])), 2)
	if n == 1 {
		fmt.Print("Press Enter to close.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
}
