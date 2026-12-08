// Package config resolves the API key and base URL from the environment,
// the OS keychain and an on-disk config file.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rocketreach/rocketreach-go"
	"github.com/zalando/go-keyring"
	"gopkg.in/yaml.v3"
)

// Environment variables that override the stored configuration.
const (
	EnvAPIKey  = "ROCKETREACH_API_KEY"
	EnvBaseURL = "ROCKETREACH_BASE_URL"
	EnvConfig  = "ROCKETREACH_CONFIG_DIR"
)

// Where the API key is kept in the OS keychain.
const (
	KeyringService = "rocketreach-cli"
	KeyringUser    = "api-key"
)

// Source describes where a credential was found or stored.
type Source string

// Places a credential can come from.
const (
	SourceNone    Source = ""
	SourceEnv     Source = "environment (" + EnvAPIKey + ")"
	SourceKeyring Source = "OS keychain"
	SourceFile    Source = "config file"
)

// Config is the on-disk configuration file.
type Config struct {
	APIKey  string `yaml:"api_key,omitempty"`
	BaseURL string `yaml:"base_url,omitempty"`
}

// Dir returns the configuration directory: $ROCKETREACH_CONFIG_DIR, else
// $XDG_CONFIG_HOME/rocketreach, else ~/.config/rocketreach.
func Dir() (string, error) {
	if d := os.Getenv(EnvConfig); d != "" {
		return d, nil
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "rocketreach"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "rocketreach"), nil
}

// Path returns the config file path.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.yaml"), nil
}

// Load reads the config file. A missing file yields an empty Config.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	return &c, nil
}

// Save writes the config file with owner-only permissions.
func Save(c *Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// ResolveAPIKey finds the API key, checking the environment, then the OS
// keychain, then the config file. It returns an empty key and SourceNone
// when none is set.
func ResolveAPIKey() (string, Source, error) {
	if k := os.Getenv(EnvAPIKey); k != "" {
		return k, SourceEnv, nil
	}
	if k, err := keyring.Get(KeyringService, KeyringUser); err == nil && k != "" {
		return k, SourceKeyring, nil
	}
	c, err := Load()
	if err != nil {
		return "", SourceNone, err
	}
	if c.APIKey != "" {
		return c.APIKey, SourceFile, nil
	}
	return "", SourceNone, nil
}

// StoreAPIKey saves the key and removes it from the other store, so a stale
// copy can't linger or shadow the new one. Unless insecure is set, it uses the
// OS keychain and falls back to the config file only when no keychain is
// available (e.g. headless Linux). With insecure set, it writes the config
// file in plain text.
func StoreAPIKey(key string, insecure bool) (Source, error) {
	if !insecure {
		if err := keyring.Set(KeyringService, KeyringUser, key); err == nil {
			return SourceKeyring, setFileKey("")
		}
	} else {
		// Ignore errors: either nothing is stored there, or there's no keychain.
		_ = keyring.Delete(KeyringService, KeyringUser)
	}
	if err := setFileKey(key); err != nil {
		return SourceNone, err
	}
	return SourceFile, nil
}

// DeleteAPIKey removes the key from the keychain and the config file.
func DeleteAPIKey() error {
	// Ignore keychain errors: either nothing is stored there, or there's no keychain.
	_ = keyring.Delete(KeyringService, KeyringUser)
	return setFileKey("")
}

// setFileKey sets api_key in the config file, keeping its other settings. It
// doesn't create the file just to clear a key that isn't there.
func setFileKey(key string) error {
	c, err := Load()
	if err != nil {
		return err
	}
	if c.APIKey == key {
		return nil
	}
	c.APIKey = key
	return Save(c)
}

// ResolveBaseURL picks the base URL: flag, then environment, then config
// file, then the client's production default.
func ResolveBaseURL(flag string) string {
	if flag != "" {
		return flag
	}
	if u := os.Getenv(EnvBaseURL); u != "" {
		return u
	}
	if c, err := Load(); err == nil && c.BaseURL != "" {
		return c.BaseURL
	}
	return rocketreach.DefaultBaseURL
}
