// Package appenv resolves the Zappex environment.
package appenv

import (
	"os"
	"path/filepath"
)

// Get reads only the requested environment variable.
func Get(name string) string {
	return os.Getenv(name)
}

// FromMap reads only the requested variable from a saved client's environment.
func FromMap(values map[string]string, name string) string {
	return values[name]
}

// DataHome computes a path without creating or migrating user data.
func DataHome(userHome string) string {
	if configured := Get("ZAPPEX_HOME"); configured != "" {
		return configured
	}
	return filepath.Join(userHome, ".zappex")
}
