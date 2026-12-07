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

	// Environment variables that override the config file, letting
	// deployments (containers, systemd units, CI piped commands) adapt the
	// layout per invocation without touching the file.
	envAddrVar = "DOCS_LIBRARY_MCP_ADDR"
	envDBVar   = "DOCS_LIBRARY_MCP_DB"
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

// Load resolves the on-disk layout and server settings in precedence order:
// built-in defaults, then optional config.yaml overrides, then the
// DOCS_LIBRARY_MCP_* environment variables. CLI flags are applied on top by
// the commands themselves, so a flag always wins over everything resolved
// here. The config file is optional and YAML-keyed; a missing file leaves
// the defaults intact.
func Load() (Config, error) {
	cfg := Default()
	cfg, err := applyConfigFile(cfg)
	if err != nil {
		return Config{}, err
	}
	cfg = applyEnvOverrides(cfg)
	if err := createDirectories(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// applyConfigFile overrides the resolved defaults with the optional YAML
// config file, whose snake_case keys mirror the documented schema.
func applyConfigFile(cfg Config) (Config, error) {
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

// applyEnvOverrides overlays the DOCS_LIBRARY_MCP_* variables on top of the
// config file so the process environment wins. An empty value counts as
// unset, matching the XDG convention used for the root directories.
func applyEnvOverrides(cfg Config) Config {
	if addr := os.Getenv(envAddrVar); addr != "" {
		cfg.Addr = addr
	}
	if dbPath := os.Getenv(envDBVar); dbPath != "" {
		cfg.DBPath = dbPath
	}
	return cfg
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

// createDirectories materialises the application directories of the fully
// resolved configuration on first run so a cold machine needs no manual
// setup, including the custom directories that overrides point at.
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
