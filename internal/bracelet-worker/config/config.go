package config

import (
	"errors"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	APIURL       string `yaml:"api_url"`
	RedisURL     string `yaml:"redis_url"`
	DBServiceURL string `yaml:"db_service_url"`
}

func dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".bracelet-worker"), nil
}

func Save(cfg Config) error {
	d, err := dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0700); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(d, "config.yaml"), data, 0600)
}

func Load() (Config, error) {
	d, err := dir()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(filepath.Join(d, "config.yaml"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, errors.New("no config found — run `bracelet-worker init <api_url> <token>` first")
		}
		return Config{}, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
