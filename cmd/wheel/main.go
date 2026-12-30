// Command wheel serves a wheel of fortune drawn by an Infinite Noise or TrueRNG hardware key.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"infnoise-wheel/internal/app"
	"infnoise-wheel/internal/trng"
	"infnoise-wheel/internal/web"
)

var version = "dev" // set by the release build

const usage = `Wheel of fortune drawn by an Infinite Noise or TrueRNG hardware key.

Usage: wheel [command] [options]

Commands:
  run              run in this window (default)
  install          install and start the Windows service (as administrator)
  uninstall        stop and remove the service; your data is kept
  start, stop      control the service
  reset-password   forget the administrator password at the next start
  version          print the version

Options:
`

type options struct {
	dir                    string
	publicPort, adminPort  int
	publicAddr, adminAddr  string
	simulate, simulateTrue bool
}

func main() {
	log.SetFlags(log.LstdFlags)
	args := os.Args[1:]
	command := "run"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	var o options
	flags := flag.NewFlagSet("wheel", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprint(os.Stderr, usage); flags.PrintDefaults() }
	flags.StringVar(&o.dir, "data-dir", "", "folder for the settings, names and winners")
	flags.IntVar(&o.publicPort, "public-port", 0, "port of the public wheel (saved; first run: 8080)")
	flags.IntVar(&o.adminPort, "admin-port", 0, "port of the administration page (saved; first run: 8081)")
	flags.StringVar(&o.publicAddr, "public-addr", "", "address the public port listens on (saved; first run: 127.0.0.1)")
	flags.StringVar(&o.adminAddr, "admin-addr", "", "address the administration port listens on (saved; first run: 127.0.0.1)")
	flags.BoolVar(&o.simulate, "simulate", false, "development only: use a software model of an Infinite Noise key")
	flags.BoolVar(&o.simulateTrue, "simulate-truerng", false, "development only: use a software model of a TrueRNG key")
	flags.Parse(args)
	if flags.NArg() > 0 {
		flags.Usage()
		os.Exit(2)
	}
	if err := dispatch(command, o); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		pauseIfOwnWindow()
		os.Exit(1)
	}
}

func dispatch(command string, o options) error {
	switch command {
	case "run":
		if isService() {
			return runService(o)
		}
		if o.dir == "" {
			o.dir = consoleDir()
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return run(ctx, o, func(s app.Settings, dir string) {
			fmt.Printf("\nPublic wheel:    http://%s:%d/\nAdministration:  http://%s:%d/\nData folder:     %s\n",
				s.PublicAddr, s.PublicPort, s.AdminAddr, s.AdminPort, dir)
			if code := setupCode(dir); code != "" {
				fmt.Printf("Setup code:      %s\n", code)
			}
			fmt.Print("\nPress Ctrl+C to stop.\n\n")
		})
	case "install":
		return installService(o)
	case "uninstall":
		return uninstallService()
	case "start":
		return startService()
	case "stop":
		return stopService()
	case "reset-password":
		if o.dir == "" {
			o.dir = installedDir()
		}
		if _, err := os.Stat(filepath.Join(o.dir, "state.json")); err != nil {
			return fmt.Errorf("no saved data in %s; use --data-dir to name the folder: %w", o.dir, err)
		}
		if err := web.RequestPasswordReset(o.dir); err != nil {
			return err
		}
		fmt.Println("Done. Restart the wheel, then open the administration page with the new setup code from", filepath.Join(o.dir, "setup-code.txt"))
		return nil
	case "version":
		fmt.Println(version)
		return nil
	}
	return fmt.Errorf("unknown command %q; try wheel --help", command)
}

func setupCode(dir string) string {
	code, err := os.ReadFile(filepath.Join(dir, "setup-code.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(code))
}

// configure opens the state and saves the ports given on the command line.
func configure(o options) (*app.App, error) {
	if err := os.MkdirAll(o.dir, 0o700); err != nil {
		return nil, err
	}
	a, err := app.Open(o.dir)
	if err != nil {
		return nil, err
	}
	s := a.Settings()
	for _, f := range []struct {
		value  int
		target *int
	}{{o.publicPort, &s.PublicPort}, {o.adminPort, &s.AdminPort}} {
		if f.value != 0 {
			*f.target = f.value
		}
	}
	for _, f := range []struct {
		value  string
		target *string
	}{{o.publicAddr, &s.PublicAddr}, {o.adminAddr, &s.AdminAddr}} {
		if f.value != "" {
			*f.target = f.value
		}
	}
	if o.publicPort != 0 || o.adminPort != 0 || o.publicAddr != "" || o.adminAddr != "" {
		if err := a.SetSettings(s); err != nil {
			return nil, fmt.Errorf("invalid port or address: %w", err)
		}
	}
	return a, nil
}

// run serves until ctx ends. ready is called once both ports are open.
func run(ctx context.Context, o options, ready func(app.Settings, string)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a, err := configure(o)
	if err != nil {
		return err
	}
	open := trng.OpenUSB
	simulated := o.simulate || o.simulateTrue
	if simulated {
		log.Print("SIMULATED generator: draws are not backed by hardware")
		open = trng.OpenSimulated
		if o.simulateTrue {
			open = trng.OpenSimulatedTrueRNG
		}
	}
	var key *trng.Manager
	last := trng.State("")
	key = trng.NewManager(open, a.Settings().Key(), simulated, func() {
		if s := key.Status(); s.State != last {
			last = s.State
			log.Printf("hardware key: %s %s %s", s.State, s.Kind, s.Error)
		}
		a.Notify()
	})
	a.SetSource(key)

	srv, err := web.New(ctx, a, o.dir)
	if err != nil {
		return err
	}
	if err := srv.Start(); err != nil {
		return err
	}
	defer srv.Close()
	stopped := make(chan struct{})
	go func() { key.Run(ctx); close(stopped) }()
	ready(a.Settings(), o.dir)
	<-ctx.Done()
	<-stopped
	return nil
}

// logToFile sends the log to a file in dir, starting afresh above 5 MB.
func logToFile(dir string) (io.Closer, error) {
	path := filepath.Join(dir, "wheel.log")
	if info, err := os.Stat(path); err == nil && info.Size() > 5<<20 {
		if err := os.Rename(path, path+".old"); err != nil {
			return nil, err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	log.SetOutput(f)
	return f, nil
}
