// Package config provides configuration for mcpssh
package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	Hosts       map[string]Host `json:"hosts"`
	DefaultHost string          `json:"default_host"`
}

type Host struct {
	Addr string `json:"addr"`
	User string `json:"user"`
	Key  string `json:"key"`
}

func LoadFile(name string) (*Config, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("failed to open config file: %s: %w", name, err)
	}
	defer f.Close()
	var config Config
	err = json.NewDecoder(f).Decode(&config)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON config file: %s: %w", name, err)
	}

	// Interpolate empty hosts
	if config.Hosts == nil {
		config.Hosts = make(map[string]Host)
	}

	return &config, nil
}
