// Package config resolves the on-disk layout of docs-library-mcp following
// the XDG Base Directory Specification and reads the optional YAML config
// file, so every command agrees on where data, configuration, and state live.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	appDirName     = "docs-library-mcp"
	dbFileName     = "docs.db"
	configFileName = "config.yaml"
	defaultAddr    = "127.0.0.1:8765"
	dirPerm        = 0o750
)

// Config holds the resolved on-disk layout and server settings for one run.
type Config struct {
	Addr       string // Streamable HTTP listen address, default "127.0.0.1:8765"
	DBPath     string // SQLite database, default <XDG_DATA_HOME>/docs-library-mcp/docs.db
	ConfigPath string // optional YAML file, default <XDG_CONFIG_HOME>/docs-library-mcp/config.yaml
	StateDir   string // mutable state such as logs, default <XDG_STATE_HOME>/docs-library-mcp
}

// Default resolves all paths from the environment without touching the
// filesystem, so it stays safe inside flag defaults and --help rendering.
func Default() Config {
	return Config{
		Addr:       defaultAddr,
		DBPath:     databasePath(),
		ConfigPath: configFilePath(),
		StateDir:   stateDirPath(),
	}
}

// Load resolves the XDG layout, creates the application directories on first
// run, and applies config-file overrides when the file exists. The config
// file is optional and YAML-keyed; a missing file leaves the defaults intact.
func Load() (Config, error) {
	cfg := Default()
	if err := createDirectories(cfg); err != nil {
		return Config{}, err
	}
	raw, err := readOptionalFile(cfg.ConfigPath)
	if err != nil {
		return Config{}, err
	}
	var overrides configOverrides
	if raw != nil {
		if err := yaml.Unmarshal(raw, &overrides); err != nil {
			return Config{}, fmt.Errorf("parse config file %s: %w", cfg.ConfigPath, err)
		}
	}
	return overrides.apply(cfg), nil
}

// configOverrides mirrors the optional YAML config file; empty keys leave the
// resolved default untouched.
type configOverrides struct {
	Addr   string `yaml:"addr"`
	DBPath string `yaml:"db_path"`
}

func (o configOverrides) apply(cfg Config) Config {
	if o.Addr != "" {
		cfg.Addr = o.Addr
	}
	if o.DBPath != "" {
		cfg.DBPath = o.DBPath
	}
	return cfg
}

// createDirectories materialises the XDG application directories on first run
// so a cold machine needs no manual setup.
func createDirectories(cfg Config) error {
	dirs := []string{
		filepath.Dir(cfg.DBPath),
		filepath.Dir(cfg.ConfigPath),
		cfg.StateDir,
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, dirPerm); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}
	return nil
}

// readOptionalFile returns nil for a missing config file so optionality stays
// optional; any other read failure is real and must surface.
func readOptionalFile(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config file %s: %w", path, err)
	}
	return raw, nil
}

// xdgRoot resolves an XDG environment variable, falling back to its
// $HOME-relative default and to "" when even $HOME cannot be resolved.
func xdgRoot(envVar string, homeParts ...string) string {
	if dir := os.Getenv(envVar); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	parts := append([]string{home}, homeParts...)
	return filepath.Join(parts...)
}

// databasePath falls back to a bare "docs.db" next to the working directory,
// matching the pre-config package behaviour for environments without $HOME.
func databasePath() string {
	dataHome := xdgRoot("XDG_DATA_HOME", ".local", "share")
	if dataHome == "" {
		return dbFileName
	}
	return filepath.Join(dataHome, appDirName, dbFileName)
}

func configFilePath() string {
	configHome := xdgRoot("XDG_CONFIG_HOME", ".config")
	if configHome == "" {
		return ""
	}
	return filepath.Join(configHome, appDirName, configFileName)
}

func stateDirPath() string {
	stateHome := xdgRoot("XDG_STATE_HOME", ".local", "state")
	if stateHome == "" {
		return ""
	}
	return filepath.Join(stateHome, appDirName)
}
