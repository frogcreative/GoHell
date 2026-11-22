package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

const placeholderRemote = "example.com:19132"

var ErrCreated = errors.New("config file created")

type Config struct {
	LocalAddress  string `json:"local_address"`
	RemoteAddress string `json:"remote_address"`
	TokenFile     string `json:"token_file"`
	SettingsFile  string `json:"settings_file"`
}

func Default() Config {
	return Config{
		LocalAddress:  "0.0.0.0:19132",
		RemoteAddress: placeholderRemote,
		TokenFile:     "token.json",
		SettingsFile:  "settings.json",
	}
}

// Load writes a default file and returns ErrCreated when path does not exist yet.
func Load(path string) (Config, error) {
	cfg := Default()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		out, merr := json.MarshalIndent(cfg, "", "  ")
		if merr != nil {
			return cfg, merr
		}
		if werr := os.WriteFile(path, out, 0o644); werr != nil {
			return cfg, werr
		}
		return cfg, ErrCreated
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.RemoteAddress == "" || cfg.RemoteAddress == placeholderRemote {
		return cfg, fmt.Errorf("set remote_address in %s to the server you want to join", path)
	}
	return cfg, nil
}
