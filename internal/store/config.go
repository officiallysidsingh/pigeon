package store

import (
	"errors"
	"path/filepath"
)

// defaultHistoryDays is how long history is kept when config.yaml says nothing.
const defaultHistoryDays = 30

// Config holds the settings in config.yaml.
type Config struct {
	Environment string
	HistoryDays int
}

func (s *Store) configPath() string { return filepath.Join(s.root, "config.yaml") }

// LoadConfig reads config.yaml. A missing file yields the defaults.
func (s *Store) LoadConfig() (Config, error) {
	var f configFile
	err := readYAML(s.configPath(), &f)
	if errors.Is(err, ErrNotFound) {
		return Config{HistoryDays: defaultHistoryDays}, nil
	}
	if err != nil {
		return Config{}, err
	}
	c := Config{Environment: f.Environment, HistoryDays: defaultHistoryDays}
	if f.HistoryDays != nil {
		c.HistoryDays = *f.HistoryDays
	}
	return c, nil
}

// SaveConfig writes config.yaml atomically.
func (s *Store) SaveConfig(c Config) error {
	return writeYAML(s.configPath(), &configFile{Version: fileVersion,
		Environment: c.Environment, HistoryDays: &c.HistoryDays})
}
