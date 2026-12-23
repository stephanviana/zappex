package browser

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestProfileChangesRespectLocksAndPreserveSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLASHFLOW_BROWSER_PROFILE", "")
	cfg := Config{Home: home, Profile: filepath.Join(home, DefaultProfileName), ActiveProfile: DefaultProfileName, Profiles: []string{DefaultProfileName}}
	changed, err := ChangeProfile(context.Background(), cfg, "work", true)
	if err != nil || changed.ActiveProfile != "work" {
		t.Fatal(changed, err)
	}
	if _, err := os.Stat(changed.Profile); !os.IsNotExist(err) {
		t.Fatal("profile creation launched or created Chrome files")
	}
	raw, err := os.ReadFile(settingsPath(home))
	if err != nil {
		t.Fatal(err)
	}
	release, err := AcquireWorkerLock(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeProfile(context.Background(), changed, DefaultProfileName, false); err == nil {
		t.Fatal("worker lock ignored")
	}
	release()
	after, _ := os.ReadFile(settingsPath(home))
	if string(after) != string(raw) {
		t.Fatal("settings changed while locked")
	}
	selected, err := ChangeProfile(context.Background(), changed, DefaultProfileName, false)
	if err != nil || selected.ActiveProfile != DefaultProfileName {
		t.Fatal(selected, err)
	}
	if _, err := ChangeProfile(context.Background(), selected, "../outside", true); err == nil {
		t.Fatal("unsafe name accepted")
	}
	t.Setenv("FLASHFLOW_BROWSER_PROFILE", "fixed")
	if _, err := ChangeProfile(context.Background(), selected, "another", true); err == nil {
		t.Fatal("environment override ignored")
	}
	t.Setenv("FLASHFLOW_BROWSER_PROFILE", "")
	if err := os.WriteFile(settingsPath(home), []byte("{invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeProfile(context.Background(), selected, "another", true); err == nil {
		t.Fatal("malformed settings overwritten")
	}
	malformed, _ := os.ReadFile(settingsPath(home))
	if string(malformed) != "{invalid" {
		t.Fatal("malformed settings changed")
	}

}
