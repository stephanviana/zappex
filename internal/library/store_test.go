package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleTemplate = "Cinematography: Shot {{duracao_segundos}}s.\nDialogue: \"{{fala}}\"\nVisual exclusions: pure uninterrupted footage."

const sampleBase = `<!-- flow-base:1 -->

# [common] Regras gerais

Regras comuns.

# [copy] Copy

Playbook.

# [image] Imagem

Direcao.

# [animation] Templates de animação

## Fábrica — gancho

` + "```text\n" + sampleTemplate + "\n```" + `

## Vendedora — apresentacao

` + "```text\n" + sampleTemplate + "\n```" + `

## Clonagem — direcao

` + "```text\nCinematography: Shot {{duracao_segundos}}s.\n{{direcao}}\nDialogue: \"{{fala}}\"\nVisual exclusions: pure uninterrupted footage.\n```"

func TestFilesHashMatchesNodeJSONStringify(t *testing.T) {
	got, err := FilesHash(map[string]string{"base.md": "<!-- flow-base:1 -->"})
	if err != nil {
		t.Fatal(err)
	}
	want := "87734e022d22341dc8c0007c91da8e997bf9a0f247e6c8720e806dfa77058853"
	if got != want {
		t.Fatalf("hash mismatch: got %s, want %s", got, want)
	}
}

func TestNewStoreInitializesEmptyScaffoldAndPreservesExisting(t *testing.T) {
	root := t.TempDir()
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	status, err := store.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Configured || status.Format != "modular" {
		t.Fatalf("expected unconfigured modular scaffold, got %#v", status)
	}

	// Incomplete existing files are preserved without overwrite.
	existingRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(existingRoot, "base.md"), []byte("custom"), 0o600); err != nil {
		t.Fatal(err)
	}
	preservedStore, err := NewStore(existingRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, content, err := preservedStore.ReadFile("base.md", "")
	if err != nil || content != "custom" {
		t.Fatalf("expected existing base.md preserved, got %q (%v)", content, err)
	}
}

func TestMetadataMigrationAndConflictGuard(t *testing.T) {
	root := t.TempDir()
	legacy := `{"version":1,"libraryId":"11111111-1111-4111-8111-111111111111","current":null}`
	if err := os.WriteFile(filepath.Join(root, LegacyMetadataFile), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, LegacyMetadataFile)); !os.IsNotExist(err) {
		t.Fatal("expected biblioteca.json to migrate by rename")
	}
	meta, err := ReadMetadata(root)
	if err != nil || meta.LibraryID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("unexpected migrated metadata: %#v (%v)", meta, err)
	}

	conflictRoot := t.TempDir()
	_ = os.WriteFile(filepath.Join(conflictRoot, MetadataFile), []byte(legacy), 0o600)
	_ = os.WriteFile(filepath.Join(conflictRoot, LegacyMetadataFile), []byte(`{"version":1,"libraryId":"22222222-2222-4222-8222-222222222222","current":null}`), 0o600)
	if _, err := NewStore(conflictRoot); err == nil {
		t.Fatal("expected conflicting metadata files to fail")
	}
}

func TestModularCatalogueSaveAndPublish(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "formatos"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, "base.md"), []byte(sampleBase), 0o600)
	_ = os.WriteFile(filepath.Join(root, "formatos/factory.md"), []byte("# Fábrica"), 0o600)
	_ = os.WriteFile(filepath.Join(root, "formatos/factory.json"), []byte(`{"version":1,"id":"factory","name":"Fábrica Padrão","images":{"hook":"hook","body":"body","cta":"body"},"templates":{"hook":{"file":"base.md","heading":"Fábrica"},"body":{"file":"base.md","heading":"Vendedora"},"cta":{"file":"base.md","heading":"Vendedora"}}}`), 0o600)
	_ = os.WriteFile(filepath.Join(root, "formatos/clone.md"), []byte("# Clonagem"), 0o600)
	_ = os.WriteFile(filepath.Join(root, "formatos/clone.json"), []byte(`{"version":1,"id":"clone","name":"Clonar formato de vídeo","images":{"hook":"hook","body":"body","cta":"body"},"templates":{"hook":{"file":"base.md","heading":"Clonagem"},"body":{"file":"base.md","heading":"Clonagem"},"cta":{"file":"base.md","heading":"Clonagem"}}}`), 0o600)

	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	status, err := store.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Configured || status.Problem != nil {
		t.Fatalf("expected configured library, got %#v", status)
	}
	entries, err := store.Catalogue()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 catalogue entries, got %d", len(entries))
	}
	if entries[0].ID != "clone" || entries[0].ScenePlan == nil || entries[0].Images != 3 {
		t.Fatalf("unexpected clone entry: %#v", entries[0])
	}
	if entries[1].ID != "factory" || entries[1].Images != 2 {
		t.Fatalf("unexpected factory entry: %#v", entries[1])
	}

	// Optimistic lock rejects stale hash.
	if _, err := store.SaveFile("formatos/factory.md", "# Updated", strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected stale hash to fail")
	}
	updated, err := store.SaveFile("formatos/factory.md", "# Fábrica v2", status.DraftHash)
	if err != nil {
		t.Fatal(err)
	}
	rev, err := store.Publish(updated.DraftHash, "Snapshot teste")
	if err != nil {
		t.Fatal(err)
	}
	readPath, readText, err := store.ReadFile("formatos/factory.md", rev.Revision)
	if err != nil || readPath != "formatos/factory.md" || readText != "# Fábrica v2" {
		t.Fatalf("unexpected revision read: %q %q (%v)", readPath, readText, err)
	}
}

func TestReadNamedAnimationRejectsUnsupportedTokensAndMissingExclusions(t *testing.T) {
	badToken := "## Fábrica — teste\n\n```text\n{{fala}} {{desconhecido}}\nVisual exclusions: ok\n```"
	if _, err := ReadNamedAnimation(badToken, "Fábrica"); err == nil {
		t.Fatal("expected unsupported token to fail")
	}
	noExclusions := "## Fábrica — teste\n\n```text\n{{fala}}\n```"
	if _, err := ReadNamedAnimation(noExclusions, "Fábrica"); err == nil {
		t.Fatal("expected missing Visual exclusions to fail")
	}
}

func TestBackupExportAndImportRoundTrip(t *testing.T) {
	sourceRoot := t.TempDir()
	_ = os.MkdirAll(filepath.Join(sourceRoot, "formatos"), 0o700)
	_ = os.WriteFile(filepath.Join(sourceRoot, "base.md"), []byte(sampleBase), 0o600)
	_ = os.WriteFile(filepath.Join(sourceRoot, "formatos/factory.md"), []byte("# Fábrica"), 0o600)
	_ = os.WriteFile(filepath.Join(sourceRoot, "formatos/factory.json"), []byte(`{"version":1,"id":"factory","name":"Fábrica Padrão","images":{"hook":"hook","body":"body","cta":"body"},"templates":{"hook":{"file":"base.md","heading":"Fábrica"},"body":{"file":"base.md","heading":"Vendedora"},"cta":{"file":"base.md","heading":"Vendedora"}}}`), 0o600)

	srcStore, err := NewStore(sourceRoot)
	if err != nil {
		t.Fatal(err)
	}
	srcStatus, err := srcStore.Status()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srcStore.Publish(srcStatus.DraftHash, "Backup test"); err != nil {
		t.Fatal(err)
	}
	backup, err := srcStore.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	rawBackup, err := json.Marshal(backup)
	if err != nil {
		t.Fatal(err)
	}

	destRoot := t.TempDir()
	destStore, err := NewStore(destRoot)
	if err != nil {
		t.Fatal(err)
	}
	destStatus, err := destStore.Status()
	if err != nil {
		t.Fatal(err)
	}
	imported, err := destStore.ImportBackup(rawBackup, destStatus.DraftHash)
	if err != nil {
		t.Fatal(err)
	}
	if !imported.Configured || imported.LibraryID != backup.LibraryID || imported.Revision == nil {
		t.Fatalf("unexpected imported status: %#v", imported)
	}
}
