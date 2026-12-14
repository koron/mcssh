// Package config provides configuration for mcpssh
package config

import (
	"encoding/json/v2"
	"fmt"
	"os"
)

type Config struct {
	Hosts map[string]Host `json:"hosts"`
}

type Host struct {
	Addr string `json:"addr"`
	Port int16  `json:"port"`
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
	err = json.UnmarshalRead(f, &config)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON config file: %s: %w", name, err)
	}

	// Fix hosts
	if config.Hosts == nil {
		config.Hosts = make(map[string]Host)
	}
	for k, v := range config.Hosts {
		if v.Port == 0 {
			v.Port = 22
			config.Hosts[k] = v
		}
	}

	return &config, nil
}
