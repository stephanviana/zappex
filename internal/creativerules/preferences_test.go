package creativerules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zappex/internal/library"
)

func TestGeneralRulesModesPersistAndPreserveCapturedInstructions(t *testing.T) {
	root := t.TempDir()
	official := filepath.Join(root, "official")
	personal := filepath.Join(root, "personal")
	database := filepath.Join(root, "data.sqlite")
	t.Setenv("ZAPPEX_RULES_PACKAGE", official)
	if err := library.WriteDraft(official, map[string]string{"base.md": "OFFICIAL", "formatos/demo.md": "# Demo"}); err != nil {
		t.Fatal(err)
	}
	store := Store(personal, database)
	initial, err := store.GeneralRules()
	if err != nil || initial.Mode != "official" || initial.Text != "OFFICIAL" {
		t.Fatal(initial, err)
	}
	if _, err := os.Stat(database); !os.IsNotExist(err) {
		t.Fatal("read initialized storage")
	}
	complement, err := store.SaveGeneralRules("complementary", "PERSONAL", initial.Hash)
	if err != nil || !strings.Contains(complement.Text, "OFFICIAL") || !strings.Contains(complement.Text, "PERSONAL") {
		t.Fatal(complement, err)
	}
	captured, err := store.SelectedMarkdown([]string{"official/demo"})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Store(personal, database).GeneralRules()
	if err != nil || reopened.Mode != "complementary" || reopened.Hash != complement.Hash {
		t.Fatal(reopened, err)
	}
	if _, err := store.SaveGeneralRules("personal", "stale", initial.Hash); err == nil {
		t.Fatal("stale change accepted")
	}
	customized, err := store.SaveGeneralRules("personal", "CUSTOM", reopened.Hash)
	if err != nil || customized.Text != "CUSTOM" || customized.Official != "OFFICIAL" {
		t.Fatal(customized, err)
	}
	if captured["base.md"] != complement.Text {
		t.Fatal("previous capture changed")
	}
	back, err := store.SaveGeneralRules("official", "CUSTOM", customized.Hash)
	if err != nil || back.Text != "OFFICIAL" || back.Personal != "CUSTOM" {
		t.Fatal(back, err)
	}
	if _, err := store.SaveGeneralRules("complementary", "", back.Hash); err == nil {
		t.Fatal("empty complement accepted")
	}
	if _, err := store.SaveGeneralRules("unknown", "CUSTOM", back.Hash); err == nil {
		t.Fatal("unknown mode accepted")
	}
	entries, err := os.ReadDir(personal)
	if err != nil || len(entries) != 1 || entries[0].Name() != "base.md" {
		t.Fatal("settings leaked into editable folder", entries, err)
	}
}
