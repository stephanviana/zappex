package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

const (
	MaxLibraryFileCount = 128
	MaxLibraryTotalSize = 8 * 1024 * 1024
	MaxModularFileSize  = 1 * 1024 * 1024
	MaxLegacyFileSize   = 262144
)

var (
	libraryFilePattern     = regexp.MustCompile(`^(?:(?:biblioteca|base)\.md|(?:instrucoes|formatos|fluxos|swipes)/(?:[a-zA-Z0-9_-]+/)*[a-zA-Z0-9_.-]+\.(?:md|txt|json))$`)
	instructionFilePattern = regexp.MustCompile(`^(?:(?:biblioteca|base)\.md|(?:instrucoes|formatos)/(?:[a-zA-Z0-9_-]+/)*[a-zA-Z0-9_.-]+\.(?:md|txt|json))$`)
	shaHexPattern          = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

func IsValidLibraryPath(path string) bool {
	if len(path) > 180 || !libraryFilePattern.MatchString(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

func IsInstructionPath(path string) bool {
	return IsValidLibraryPath(path) && instructionFilePattern.MatchString(path)
}

func ValidateLibraryFiles(files map[string]string) error {
	if len(files) > MaxLibraryFileCount {
		return fmt.Errorf("a biblioteca permite até %d arquivos", MaxLibraryFileCount)
	}
	var total int
	for path, text := range files {
		if !IsValidLibraryPath(path) {
			return fmt.Errorf("caminho de arquivo inválido na biblioteca: %s", path)
		}
		size := len(text)
		switch {
		case path == LibraryDocument:
			if size > MaxLibraryTotalSize {
				return fmt.Errorf("arquivo %s excede o limite de 8 MB", path)
			}
		case path == BaseDocument || strings.HasPrefix(path, "formatos/"):
			if size > MaxModularFileSize {
				return fmt.Errorf("arquivo %s excede o limite de 1 MB", path)
			}
		default:
			if len([]rune(text)) > MaxLegacyFileSize && size > MaxLegacyFileSize {
				return fmt.Errorf("arquivo %s excede o limite", path)
			}
		}
		total += size
	}
	if total > MaxLibraryTotalSize {
		return fmt.Errorf("a biblioteca excede o limite total de 8 MB")
	}
	return nil
}

func checkLocalAncestors(path string) error {
	current, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("caminho da biblioteca inválido")
	}
	for {
		info, lerr := os.Lstat(current)
		if lerr == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("a biblioteca não admite links simbólicos")
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}

func EnsureDirectory(path string) error {
	if err := checkLocalAncestors(path); err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return fmt.Errorf("não foi possível criar a pasta da biblioteca")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("a biblioteca exige pastas locais sem links simbólicos")
	}
	return nil
}

func ReadText(path string, limit int64) (string, error) {
	if err := checkLocalAncestors(path); err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("a biblioteca exige arquivos regulares sem links simbólicos")
	}
	if info.Size() > limit {
		return "", fmt.Errorf("arquivo da biblioteca excede o limite")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if int64(len(data)) > limit {
		return "", fmt.Errorf("arquivo da biblioteca excede o limite")
	}
	return string(data), nil
}

func AtomicWrite(path, contents string) error {
	if err := EnsureDirectory(filepath.Dir(path)); err != nil {
		return err
	}
	tempPath := filepath.Join(filepath.Dir(path), ".flow-"+uuid.NewString())
	file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(contents)
	closeErr := file.Close()
	if writeErr != nil {
		_ = os.Remove(tempPath)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(tempPath)
		return closeErr
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return nil
}

func DraftFiles(root string) (map[string]string, error) {
	if err := checkLocalAncestors(root); err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, name := range []string{LibraryDocument, BaseDocument} {
		full := filepath.Join(root, name)
		if _, err := os.Lstat(full); err == nil {
			limit := int64(MaxLibraryTotalSize)
			if name == BaseDocument {
				limit = MaxModularFileSize
			}
			text, rerr := ReadText(full, limit)
			if rerr != nil {
				return nil, rerr
			}
			files[name] = text
		}
	}

	var walk func(folder, prefix string) error
	walk = func(folder, prefix string) error {
		entries, err := os.ReadDir(folder)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			full := filepath.Join(folder, entry.Name())
			info, lerr := os.Lstat(full)
			if lerr != nil {
				return lerr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("remova links simbólicos da biblioteca")
			}
			relative := prefix + "/" + entry.Name()
			if info.IsDir() {
				if err := walk(full, relative); err != nil {
					return err
				}
				continue
			}
			if !IsValidLibraryPath(relative) {
				return fmt.Errorf("caminho inválido na biblioteca: %s", relative)
			}
			if len(files) >= MaxLibraryFileCount {
				return fmt.Errorf("a biblioteca permite até %d arquivos", MaxLibraryFileCount)
			}
			text, rerr := ReadText(full, MaxModularFileSize)
			if rerr != nil {
				return rerr
			}
			files[relative] = text
		}
		return nil
	}

	for _, dir := range []string{"instrucoes", "formatos"} {
		full := filepath.Join(root, dir)
		if info, err := os.Lstat(full); err == nil {
			if err := checkLocalAncestors(full); err != nil {
				return nil, err
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return nil, fmt.Errorf("a biblioteca exige pastas locais")
			}
			if err := walk(full, dir); err != nil {
				return nil, err
			}
		}
	}
	if len(files) > 0 {
		if err := ValidateLibraryFiles(files); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func WriteDraft(root string, files map[string]string) error {
	for name, text := range files {
		if !IsValidLibraryPath(name) {
			return fmt.Errorf("caminho inválido na biblioteca: %s", name)
		}
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := AtomicWrite(target, text); err != nil {
			return err
		}
	}
	return nil
}

func ReadMetadata(root string) (InstructionMetadata, error) {
	raw, err := ReadText(filepath.Join(root, MetadataFile), MaxModularFileSize)
	if err != nil {
		return InstructionMetadata{}, err
	}
	var meta InstructionMetadata
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return InstructionMetadata{}, err
	}
	if err := validateMetadata(meta); err != nil {
		return InstructionMetadata{}, err
	}
	return meta, nil
}

func validateMetadata(meta InstructionMetadata) error {
	if meta.Version != 1 {
		return fmt.Errorf("versão de metadados incompatível")
	}
	if _, err := uuid.Parse(meta.LibraryID); err != nil {
		return fmt.Errorf("libraryId inválido nos metadados")
	}
	if meta.Current != nil && !shaHexPattern.MatchString(*meta.Current) {
		return fmt.Errorf("revisão atual inválida nos metadados")
	}
	return nil
}

func InitializeMetadata(root string) (bool, error) {
	canonical := filepath.Join(root, MetadataFile)
	legacy := filepath.Join(root, LegacyMetadataFile)
	_, hasCanonical := os.Lstat(canonical)
	_, hasLegacy := os.Lstat(legacy)

	if hasCanonical == nil {
		current, err := ReadMetadata(root)
		if err != nil {
			return false, err
		}
		if hasLegacy == nil {
			rawLegacy, err := ReadText(legacy, MaxModularFileSize)
			if err != nil {
				return false, err
			}
			var previous InstructionMetadata
			if err := json.Unmarshal([]byte(rawLegacy), &previous); err != nil {
				return false, err
			}
			if err := validateMetadata(previous); err != nil {
				return false, err
			}
			if current.LibraryID != previous.LibraryID || !equalStrPtr(current.Current, previous.Current) {
				return false, fmt.Errorf("conflito entre instrucoes.json e biblioteca.json. Preserve os arquivos e revise a identidade e a revisão")
			}
			_ = os.Remove(legacy)
		}
		return false, nil
	}
	if hasLegacy == nil {
		rawLegacy, err := ReadText(legacy, MaxModularFileSize)
		if err != nil {
			return false, err
		}
		var previous InstructionMetadata
		if err := json.Unmarshal([]byte(rawLegacy), &previous); err != nil {
			return false, err
		}
		if err := validateMetadata(previous); err != nil {
			return false, err
		}
		if err := os.Rename(legacy, canonical); err != nil {
			return false, err
		}
		return false, nil
	}
	encoded, err := marshalPrettyJSON(InstructionMetadata{
		Version:   1,
		LibraryID: uuid.NewString(),
		Current:   nil,
	})
	if err != nil {
		return false, err
	}
	if err := AtomicWrite(canonical, encoded+"\n"); err != nil {
		return false, err
	}
	return true, nil
}

func equalStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
