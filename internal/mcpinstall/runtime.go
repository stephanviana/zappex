package mcpinstall

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// The stdio host will launch this path again after the current app exits.
func persistentExecutable(path string) (string, error) {
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		path = exe
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("O executável FlashFlow deve usar caminho absoluto.")
	}
	path = filepath.Clean(path)
	name := strings.ToLower(filepath.Base(path))
	dir := filepath.Dir(path)
	bridge := filepath.Base(filepath.Dir(dir)) == ".cache" && strings.HasPrefix(filepath.Base(dir), "dev-")
	if bridge || strings.Contains(filepath.ToSlash(path), "/go-build") ||
		strings.HasSuffix(name, ".test") || strings.HasSuffix(name, ".test.exe") {
		return "", errors.New("Instale o MCP pelo FlashFlow em um caminho permanente. A ponte e os testes usam executáveis temporários.")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0) {
		return "", errors.New("O executável FlashFlow não está disponível no caminho indicado.")
	}
	return path, nil
}

// The IDE may run in a different working directory and environment.
func applyBrowserEnvironment(env map[string]string) error {
	for _, key := range []string{"FLASHFLOW_HOME", "FLASHFLOW_BROWSER_HOME", "FLASHFLOW_DOWNLOADS_DIR", "FLASHFLOW_BROWSER_CHROME"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			absolute, err := filepath.Abs(value)
			if err != nil {
				return err
			}
			env[key] = absolute
		}
	}
	if profile := strings.TrimSpace(os.Getenv("FLASHFLOW_BROWSER_PROFILE")); profile != "" {
		env["FLASHFLOW_BROWSER_PROFILE"] = profile
	}
	return nil
}
