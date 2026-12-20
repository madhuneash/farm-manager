package main

import (
	"bufio"
	"os"
	"strings"
)

// loadDotEnv sets variables from a .env file (NAME=value per line, # comments, optional quotes) that aren't
// already set, so keys can live in one file that git ignores. A missing file is fine.
func loadDotEnv(path string) (int, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		name, value, ok := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			continue
		}
		if len(value) >= 2 && (value[0] == '"' && value[len(value)-1] == '"' || value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		} else if i := strings.Index(value, " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		if value == "" {
			continue // an empty line in the template leaves the setting off
		}
		if _, set := os.LookupEnv(name); set {
			continue
		}
		os.Setenv(name, value)
		n++
	}
	return n, sc.Err()
}
