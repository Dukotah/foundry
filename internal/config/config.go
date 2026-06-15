// Package config loads foundry's runtime configuration from flags and
// environment variables. Everything has a sensible zero-config default so a
// stranger can run `foundry serve` and have a working instance immediately.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"os"
)

type Config struct {
	Addr      string // listen address, e.g. ":8080"
	DBPath    string // path to the SQLite file
	AdminPass string // admin password for the dashboard
	BaseURL   string // public base URL, used to build the tracking snippet

	SessionKey    []byte // HMAC key for signed session cookies
	GeneratedPass bool   // true if AdminPass was auto-generated this run
}

// Load reads configuration. Precedence: flags > env > defaults.
// It is safe to call once at startup. fs is the flag set to register on
// (pass flag.CommandLine for the default).
func Load(fs *flag.FlagSet, args []string) (*Config, error) {
	c := &Config{}
	fs.StringVar(&c.Addr, "addr", env("FOUNDRY_ADDR", ":8080"), "listen address")
	fs.StringVar(&c.DBPath, "db", env("FOUNDRY_DB", "foundry.db"), "path to the SQLite database file")
	fs.StringVar(&c.AdminPass, "admin-password", os.Getenv("FOUNDRY_ADMIN_PASSWORD"), "admin dashboard password (auto-generated if empty)")
	fs.StringVar(&c.BaseURL, "base-url", env("FOUNDRY_BASE_URL", ""), "public base URL (e.g. https://app.example.com); used for the analytics snippet")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	if c.AdminPass == "" {
		c.AdminPass = randHex(9)
		c.GeneratedPass = true
	}
	if k := os.Getenv("FOUNDRY_SESSION_KEY"); k != "" {
		c.SessionKey = []byte(k)
	} else {
		c.SessionKey = randBytes(32)
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func randHex(n int) string {
	return hex.EncodeToString(randBytes(n))
}
