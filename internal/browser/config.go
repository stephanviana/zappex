package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"zappex/internal/appenv"
)

// DefaultProfileName is the default Chrome user-data directory under the browser home.
const DefaultProfileName = "chrome-profile"

var profileNamePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9_-]{0,48}[a-z0-9])?$`)

// Config describes the dedicated Chrome profile, executable, and download directory.
type Config struct {
	Home          string   `json:"home"`
	Profile       string   `json:"profile"`
	ActiveProfile string   `json:"activeProfile"`
	Profiles      []string `json:"profiles"`
	Executable    string   `json:"executable,omitempty"`
	DownloadsDir  string   `json:"downloadsDir"`
}

// Settings persists user-selected Chrome executable and profile names inside Home.
type Settings struct {
	Version       int      `json:"version"`
	Platform      string   `json:"platform"`
	Chrome        string   `json:"chrome,omitempty"`
	ActiveProfile string   `json:"activeProfile,omitempty"`
	Profiles      []string `json:"profiles,omitempty"`
}

// ProfileDirectory computes the filesystem path for a named profile under browserHome.
func ProfileDirectory(browserHome, name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == DefaultProfileName {
		return filepath.Join(browserHome, DefaultProfileName), nil
	}
	if !profileNamePattern.MatchString(trimmed) {
		return "", Errorf("invalid_profile", "Nome de perfil inválido: use letras minúsculas, números, hífen ou sublinhado (2 a 50 caracteres).")
	}
	return filepath.Join(browserHome, "profiles", trimmed), nil
}

// LoadConfig resolves Chrome configuration from ZAPPEX_BROWSER_* environment variables and settings.json.
func LoadConfig() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, Errorf("browser_config_invalid", "Pasta do usuário indisponível: %v", err)
	}
	rootDir := strings.TrimSpace(appenv.Get("ZAPPEX_HOME"))
	if rootDir == "" {
		rootDir = filepath.Join(home, ".flashflow")
	}
	browserHome := strings.TrimSpace(appenv.Get("ZAPPEX_BROWSER_HOME"))
	if browserHome == "" {
		browserHome = filepath.Join(rootDir, "browser")
	}
	browserHome, err = filepath.Abs(browserHome)
	if err != nil {
		return Config{}, Errorf("browser_config_invalid", "ZAPPEX_BROWSER_HOME inválido: %v", err)
	}

	downloadsDir := strings.TrimSpace(appenv.Get("ZAPPEX_DOWNLOADS_DIR"))
	if downloadsDir == "" {
		downloadsDir = filepath.Join(home, "Downloads")
	}
	downloadsDir, err = filepath.Abs(downloadsDir)
	if err != nil {
		return Config{}, Errorf("browser_config_invalid", "ZAPPEX_DOWNLOADS_DIR inválido: %v", err)
	}

	settings, _ := readSettings(browserHome)
	activeProfile := strings.TrimSpace(appenv.Get("ZAPPEX_BROWSER_PROFILE"))
	if activeProfile == "" && settings != nil && settings.ActiveProfile != "" {
		activeProfile = settings.ActiveProfile
	}
	if activeProfile == "" {
		activeProfile = DefaultProfileName
	}

	profilePath, err := ProfileDirectory(browserHome, activeProfile)
	if err != nil {
		return Config{}, err
	}

	profiles := mergeProfiles(DefaultProfileName, settings, activeProfile)
	executable := strings.TrimSpace(appenv.Get("ZAPPEX_BROWSER_CHROME"))
	if executable == "" && settings != nil && settings.Platform == runtime.GOOS {
		executable = settings.Chrome
	}

	return Config{
		Home:          browserHome,
		Profile:       profilePath,
		ActiveProfile: activeProfile,
		Profiles:      profiles,
		Executable:    executable,
		DownloadsDir:  downloadsDir,
	}, nil
}

// ChromeExecutable validates configured Chrome path or locates a standard installation.
func ChromeExecutable(cfg Config) (string, error) {
	if strings.TrimSpace(cfg.Executable) != "" {
		exe := filepath.Clean(cfg.Executable)
		info, err := os.Lstat(exe)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", Errorf("chrome_missing", "Executável Chrome configurado em ZAPPEX_BROWSER_CHROME não existe ou não é um arquivo regular: %s", exe)
		}
		return exe, nil
	}
	for _, candidate := range standardChromePaths() {
		info, err := os.Lstat(candidate)
		if err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", Errorf("chrome_missing", "Google Chrome não encontrado. Defina ZAPPEX_BROWSER_CHROME; nenhuma instalação automática é feita.")
}

// SaveBrowserExecutable validates and persists a custom Chrome binary path into settings.json.
func SaveBrowserExecutable(cfg Config, executable string) (Config, error) {
	next := cfg
	next.Executable = strings.TrimSpace(executable)
	resolved, err := ChromeExecutable(next)
	if err != nil {
		return Config{}, err
	}
	next.Executable = resolved
	existing, readErr := readSettings(cfg.Home)
	if readErr != nil && !os.IsNotExist(readErr) {
		return Config{}, Errorf("browser_config_invalid", "A configuração existente foi preservada: %v", readErr)
	}
	if existing == nil {
		existing = &Settings{Version: 1}
	}
	existing.Version = 1
	existing.Platform = runtime.GOOS
	existing.Chrome = resolved
	if existing.ActiveProfile == "" {
		existing.ActiveProfile = cfg.ActiveProfile
	}
	existing.Profiles = mergeProfiles(DefaultProfileName, existing, existing.ActiveProfile)
	if err := writeSettings(cfg.Home, *existing); err != nil {
		return Config{}, err
	}
	next.Profiles = existing.Profiles
	return next, nil
}

// SaveBrowserProfile switches the active persistent browser profile inside settings.json.
func SaveBrowserProfile(cfg Config, name string) (Config, error) {
	profilePath, err := ProfileDirectory(cfg.Home, name)
	if err != nil {
		return Config{}, err
	}
	active := strings.TrimSpace(name)
	if active == "" {
		active = DefaultProfileName
	}
	existing, readErr := readSettings(cfg.Home)
	if readErr != nil && !os.IsNotExist(readErr) {
		return Config{}, Errorf("browser_config_invalid", "A configuração existente foi preservada: %v", readErr)
	}
	if existing == nil {
		existing = &Settings{Version: 1, Platform: runtime.GOOS}
	}
	existing.Version = 1
	if existing.Platform == "" {
		existing.Platform = runtime.GOOS
	}
	existing.ActiveProfile = active
	existing.Profiles = mergeProfiles(DefaultProfileName, existing, active)
	if err := writeSettings(cfg.Home, *existing); err != nil {
		return Config{}, err
	}
	cfg.ActiveProfile = active
	cfg.Profile = profilePath
	cfg.Profiles = existing.Profiles
	return cfg, nil
}

func standardChromePaths() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
			if base := os.Getenv(env); base != "" {
				out = append(out, filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
			}
		}
		return out
	case "darwin":
		return []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}
	default:
		return []string{
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
		}
	}
}

func mergeProfiles(def string, s *Settings, extra string) []string {
	seen := map[string]bool{def: true}
	out := []string{def}
	if s != nil {
		for _, p := range s.Profiles {
			if p != "" && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	if extra != "" && !seen[extra] {
		seen[extra] = true
		out = append(out, extra)
	}
	return out
}

func settingsPath(home string) string {
	return filepath.Join(home, "settings.json")
}

func readSettings(home string) (*Settings, error) {
	raw, err := os.ReadFile(settingsPath(home))
	if err != nil {
		return nil, err
	}
	var s Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func writeSettings(home string, s Settings) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(home, "settings.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, settingsPath(home))
}
