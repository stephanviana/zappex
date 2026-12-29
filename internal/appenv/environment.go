// Package appenv resolves the Zappex environment with legacy name compatibility.
package appenv

import (
	"os"
	"path/filepath"
	"strings"
)

// Get gives an explicitly set ZAPPEX_* variable priority, including an empty
// value. Older FLASHFLOW_* variables remain readable during the transition.
func Get(name string) string {
	if value, exists := os.LookupEnv(name); exists {
		return value
	}
	if suffix, ok := strings.CutPrefix(name, "ZAPPEX_"); ok {
		return os.Getenv("FLASHFLOW_" + suffix)
	}
	return ""
}

// FromMap applies the same precedence to a saved client's environment.
func FromMap(values map[string]string, name string) string {
	if value, exists := values[name]; exists {
		return value
	}
	if suffix, ok := strings.CutPrefix(name, "ZAPPEX_"); ok {
		return values["FLASHFLOW_"+suffix]
	}
	return ""
}

// DataHome computes a path without creating or migrating user data.
func DataHome(userHome string) string {
	if configured := Get("ZAPPEX_HOME"); configured != "" {
		return configured
	}
	return filepath.Join(userHome, ".zappex")
}
