package main

import (
	"bufio"
	"os"
	"strings"
)

// loadDotenv loads KEY=VALUE pairs from a .env file (if present) into the process
// environment, without overriding variables already set in the real environment.
// It's a convenience for local runs — copy .env.example to .env and go. A missing
// file is not an error. Stdlib only; supports `#` comments, a leading `export `,
// and single- or double-quoted values.
func loadDotenv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // no .env — that's fine
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' && val[len(val)-1] == '"' || val[0] == '\'' && val[len(val)-1] == '\'') {
			val = val[1 : len(val)-1] // strip surrounding quotes
		}
		if key != "" {
			if _, set := os.LookupEnv(key); !set {
				_ = os.Setenv(key, val)
			}
		}
	}
}

// env returns the value of key, or def when it is unset or empty.
func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
