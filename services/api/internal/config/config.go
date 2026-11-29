package config

import (
	"os"
	"strconv"
)

// Config mirrors the proven layout: minimal local profile, PG advanced.
type Config struct {
	Addr           string
	DatabaseURL    string
	AllowAnon      bool
	RateLimitRPM   int
	BodyLimitBytes int64
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}

// Load reads process environment (12-factor, same as sibling projects).
func Load() Config {
	return Config{
		Addr:           env("ADDR", ":8093"),
		DatabaseURL:    env("DATABASE_URL", ""),
		AllowAnon:      env("ALLOW_ANON", "") == "1" || env("ALLOW_ANON", "") == "true",
		RateLimitRPM:   envInt("RATE_LIMIT_RPM", 300),
		BodyLimitBytes: int64(envInt("BODY_LIMIT_BYTES", 4*1024*1024)),
	}
}
