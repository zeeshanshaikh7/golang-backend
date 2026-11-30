package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port        string
	Env         string
	DatabaseURL string
	JWTSecret   string
}

func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("load .env: %w", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		return nil, errors.New("PORT is required")
	}

	env := os.Getenv("ENV")
	if env == "" {
		return nil, errors.New("ENV is required")
	}

	databaseUrl := os.Getenv("DATABASE_URL")
	if databaseUrl == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	JWTSecret := os.Getenv("JWT_SECRET")
	if JWTSecret == "" {
		return nil, errors.New("JWT_SECRET is required")
	}

	return &Config{
		Port:        port,
		Env:         env,
		DatabaseURL: databaseUrl,
		JWTSecret:   JWTSecret,
	}, nil
}
