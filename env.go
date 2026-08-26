package main

import (
	"bufio"
	"os"
	"strings"
)

// loadEnv reads a dotenv-style file and puts KEY=VALUE pairs into the
// process environment, without overriding variables that are already set.
func loadEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(strings.Trim(value, `"'`))
		if key != "" && os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
	return sc.Err()
}
