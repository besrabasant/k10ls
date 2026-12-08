// SPDX-License-Identifier: MIT
// Version: 1.0.0

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"github.com/besrabasant/k10ls/pkg/forwarder"
)

// settingsFilename is the profile-scoped TOML file read at plugin startup.
const settingsFilename = "k10ls.toml"

// settings maps sshtm profile names to Kubernetes forwarding configurations.
type settings struct {
	Profiles map[string]forwarder.Config `toml:"profiles"`
}

func loadSettings(dir string) (settings, error) {
	if dir == "" {
		return settings{}, errors.New("sshtm did not provide a plugin config directory")
	}
	return readSettings(filepath.Join(dir, settingsFilename))
}

func readSettings(path string) (settings, error) {
	if err := os.Chmod(path, 0600); err != nil && !errors.Is(err, os.ErrNotExist) {
		return settings{}, fmt.Errorf("restrict plugin settings: %w", err)
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings{}, nil
	}
	if err != nil {
		return settings{}, fmt.Errorf("read plugin settings: %w", err)
	}
	return decodeSettings(data)
}

func decodeSettings(data []byte) (settings, error) {
	var value settings
	if _, err := toml.Decode(string(data), &value); err != nil {
		return settings{}, fmt.Errorf("parse plugin settings: %w", err)
	}
	for name, config := range value.Profiles {
		if name == "" {
			return settings{}, errors.New("plugin settings contain an empty profile name")
		}
		if err := forwarder.ValidateConfig(config); err != nil {
			return settings{}, fmt.Errorf("invalid config for profile %q: %w", name, err)
		}
	}
	return value, nil
}
