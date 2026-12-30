package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"infnoise-wheel/internal/sp80090b"
	"infnoise-wheel/internal/trng"
)

// Settings are everything the administrator can configure.
type Settings struct {
	PublicAddr     string   `json:"publicAddr"`
	PublicPort     int      `json:"publicPort"`
	PublicBase     string   `json:"publicBase"`
	AdminAddr      string   `json:"adminAddr"`
	AdminPort      int      `json:"adminPort"`
	AdminBase      string   `json:"adminBase"`
	TrustedProxies []string `json:"trustedProxies"`

	Title       string  `json:"title"`
	Language    string  `json:"language"` // "auto", "en", "fr" or "es"
	AutoRemove  bool    `json:"autoRemove"`
	SpinSeconds int     `json:"spinSeconds"`
	ShowNIST    bool    `json:"showNist"`
	Threshold   float64 `json:"threshold"`
	KeyType     string  `json:"keyType"` // "auto", "infnoise" or "truerng"
	KeySerial   string  `json:"keySerial"`

	HideFallback bool `json:"hideFallback"` // do not tell the public about computer draws
	RequireKey   bool `json:"requireKey"`   // never draw with the computer
}

// DefaultSettings returns the first-run configuration.
func DefaultSettings() Settings {
	return Settings{
		PublicAddr: "127.0.0.1", PublicPort: 8080,
		AdminAddr: "127.0.0.1", AdminPort: 8081,
		TrustedProxies: []string{"127.0.0.0/8", "::1/128"},
		Language:       "auto", SpinSeconds: 8, Threshold: sp80090b.DefaultClaim, KeyType: string(trng.KindAny),
	}
}

// Key returns the hardware key the administrator chose.
func (s Settings) Key() trng.Key { return trng.Key{Kind: trng.Kind(s.KeyType), Serial: s.KeySerial} }

// Error is a problem the web pages translate by its code.
type Error string

func (e Error) Error() string { return string(e) }

// Error codes shown to the administrator.
const (
	ErrPort       = Error("bad_port")
	ErrSamePort   = Error("same_port")
	ErrAddress    = Error("bad_address")
	ErrBasePath   = Error("bad_base_path")
	ErrProxy      = Error("bad_proxy")
	ErrLanguage   = Error("bad_language")
	ErrRange      = Error("bad_range")
	ErrTooLong    = Error("too_long")
	ErrTooMany    = Error("too_many")
	ErrNoNames    = Error("no_names")
	ErrSpinning   = Error("spinning")
	ErrNoKey      = Error("no_key")
	ErrNoTRNG     = Error("no_trng")
	ErrNISTActive = Error("nist_running")
)

var (
	basePath  = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+$`)
	keySerial = regexp.MustCompile(`^[A-Za-z0-9]{0,15}$`)
)

// Normalize validates s and puts it in canonical form.
func (s Settings) Normalize() (Settings, error) {
	if s.PublicPort < 1 || s.PublicPort > 65535 || s.AdminPort < 1 || s.AdminPort > 65535 {
		return s, ErrPort
	}
	if s.PublicPort == s.AdminPort {
		return s, ErrSamePort
	}
	for _, a := range []*string{&s.PublicAddr, &s.AdminAddr} {
		*a = strings.TrimSpace(*a)
		if net.ParseIP(*a) == nil {
			return s, ErrAddress
		}
	}
	for _, b := range []*string{&s.PublicBase, &s.AdminBase} {
		*b = strings.Trim(strings.TrimSpace(*b), "/")
		if *b == "" {
			continue
		}
		*b = "/" + *b
		if !basePath.MatchString(*b) || strings.Contains(*b+"/", "/./") || strings.Contains(*b+"/", "/../") {
			return s, ErrBasePath
		}
	}
	proxies := []string{}
	for _, p := range s.TrustedProxies {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			addr, err := netip.ParseAddr(p)
			if err != nil {
				return s, ErrProxy
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		proxies = append(proxies, prefix.Masked().String())
	}
	s.TrustedProxies = proxies
	if !slices.Contains([]string{"auto", "en", "fr", "es"}, s.Language) {
		return s, ErrLanguage
	}
	if !slices.Contains([]string{string(trng.KindAny), string(trng.KindInfnoise), string(trng.KindTrueRNG)}, s.KeyType) {
		return s, ErrRange
	}
	if s.SpinSeconds < 2 || s.SpinSeconds > 60 || !(s.Threshold >= 0.05 && s.Threshold <= 1) || !keySerial.MatchString(s.KeySerial) {
		return s, ErrRange
	}
	s.Title = cleanText(s.Title)
	if utf8.RuneCountInString(s.Title) > 120 {
		return s, ErrTooLong
	}
	return s, nil
}

func cleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, s))
}

// Entry is one name on the wheel. Equal names stay separate entries.
type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Winner is one finished draw.
type Winner struct {
	Round  int       `json:"round"`
	Name   string    `json:"name"`
	Time   time.Time `json:"time"`
	Source string    `json:"source"`
}

// Random sources recorded with each winner.
const (
	SourceTRNG      = "trng"
	SourceFallback  = "fallback"
	SourceSimulated = "simulated"
	SourceNone      = "none" // draws are paused; never recorded
)

// NISTResult is a finished entropy assessment.
type NISTResult struct {
	Time       time.Time           `json:"time"`
	Kind       trng.Kind           `json:"kind"`
	Serial     string              `json:"serial"`
	Simulated  bool                `json:"simulated"`
	Samples    int                 `json:"samples"`
	MinEntropy float64             `json:"minEntropy"`
	Estimates  []sp80090b.Estimate `json:"estimates"`
}

type data struct {
	Settings       Settings    `json:"settings"`
	PasswordHash   string      `json:"passwordHash"`
	Participants   []Entry     `json:"participants"`
	Winners        []Winner    `json:"winners"` // newest first
	Round          int         `json:"round"`
	PendingRemoval string      `json:"pendingRemoval"` // entry that won the last round
	NIST           *NISTResult `json:"nist"`
}

func load(path string) (data, error) {
	d := data{Settings: DefaultSettings()}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return d, fmt.Errorf("%s is damaged: %w", path, err)
	}
	if d.NIST != nil && d.NIST.Kind == "" {
		d.NIST.Kind = trng.KindInfnoise // saved by version 1.0
	}
	if d.Settings, err = d.Settings.Normalize(); err != nil {
		return d, fmt.Errorf("%s has an invalid setting: %w", path, err)
	}
	return d, nil
}

// save replaces the file in one step, so a crash never leaves half a file.
func save(path string, d data) error {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
