package config

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"
	"strings"
)

type Config struct {
	Addr   string
	DBPath string
	Secret []byte
}

func Load() (*Config, error) {
	file := readEnvFile(".env")

	cfg := &Config{
		Addr:   pick(file, "ADDR", ":8080"),
		DBPath: pick(file, "DB_PATH", "app.db"),
	}

	secret := pick(file, "SESSION_SECRET", "")
	if secret == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}

		secret = hex.EncodeToString(buf)
		log.Printf("SESSION_SECRET не задан: взял случайный, сессии перестанут действовать после перезапуска")
	}

	cfg.Secret = []byte(secret)

	return cfg, nil
}

func readEnvFile(path string) map[string]string {
	values := map[string]string{}

	text, err := os.ReadFile(path)
	if err != nil {
		return values
	}

	for _, line := range strings.Split(string(text), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}

	return values
}

func pick(file map[string]string, name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	if value := file[name]; value != "" {
		return value
	}

	return fallback
}
