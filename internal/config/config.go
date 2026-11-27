package config

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const AppName = "MailPilot"

var (
	Version   = "0.1.0-dev"
	BuildTime = "unknown"
	Commit    = "unknown"
)

type Config struct {
	DataDir      string
	Demo         bool
	NoBrowser    bool
	Verbose      bool
	ShowVersion  bool
	ExplicitPort int
}

func Parse(args []string) (Config, error) {
	var cfg Config
	fs := flag.NewFlagSet(AppName, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&cfg.DataDir, "data-dir", "", "override the application data directory")
	fs.BoolVar(&cfg.Demo, "demo", false, "run with an isolated demo data directory")
	fs.BoolVar(&cfg.NoBrowser, "no-browser", false, "do not open the default browser")
	fs.BoolVar(&cfg.Verbose, "verbose", false, "enable debug logs")
	fs.BoolVar(&cfg.ShowVersion, "version", false, "print version information and exit")
	fs.IntVar(&cfg.ExplicitPort, "port", 0, "fixed loopback port (development only; default: ephemeral)")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	if cfg.ShowVersion {
		return cfg, nil
	}
	if cfg.DataDir == "" {
		dir, err := DefaultDataDir(cfg.Demo)
		if err != nil {
			return cfg, err
		}
		cfg.DataDir = dir
	} else {
		abs, err := filepath.Abs(cfg.DataDir)
		if err != nil {
			return cfg, fmt.Errorf("resolve data directory: %w", err)
		}
		cfg.DataDir = abs
	}
	if cfg.ExplicitPort < 0 || cfg.ExplicitPort > 65535 {
		return cfg, errors.New("port must be between 0 and 65535")
	}
	return cfg, nil
}

func DefaultDataDir(demo bool) (string, error) {
	if override := strings.TrimSpace(os.Getenv("MAILPILOT_DATA_DIR")); override != "" {
		abs, err := filepath.Abs(override)
		if err != nil {
			return "", err
		}
		return abs, nil
	}
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = os.Getenv("APPDATA")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support")
	default:
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			base = xdg
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".local", "share")
		}
	}
	if base == "" {
		return "", errors.New("cannot determine the platform application-data directory")
	}
	name := AppName
	if demo {
		name += " Demo"
	}
	return filepath.Join(base, name), nil
}

type Dirs struct {
	Root        string
	Database    string
	Attachments string
	Cache       string
	Logs        string
	Backups     string
	Temp        string
}

func EnsureDirs(root string) (Dirs, error) {
	d := Dirs{
		Root:        root,
		Database:    filepath.Join(root, "mailpilot.db"),
		Attachments: filepath.Join(root, "attachments"),
		Cache:       filepath.Join(root, "cache"),
		Logs:        filepath.Join(root, "logs"),
		Backups:     filepath.Join(root, "backups"),
		Temp:        filepath.Join(root, "tmp"),
	}
	for _, dir := range []string{d.Root, d.Attachments, d.Cache, d.Logs, d.Backups, d.Temp} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return d, fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return d, nil
}

func (d Dirs) SafeJoin(base, rel string) (string, error) {
	if rel == "" {
		return "", errors.New("empty relative path")
	}
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes the storage root")
	}
	root, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(root, clean))
	if err != nil {
		return "", err
	}
	relCheck, err := filepath.Rel(root, target)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes the storage root")
	}
	return target, nil
}
