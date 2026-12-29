package creativerules

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"strings"

	"zappex/internal/library"
)

func readChecksums(source fs.FS, required bool) (map[string]string, error) {
	file, err := source.Open("checksums.json")
	if errors.Is(err, fs.ErrNotExist) && !required {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("O pacote Creative Rules precisa incluir checksums.json válido.")
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 65537))
	if err != nil || len(raw) > 65536 {
		return nil, errors.New("Manifesto de checksums excede o limite ou não pode ser lido.")
	}
	var checksums map[string]string
	if json.Unmarshal(raw, &checksums) != nil || len(checksums) == 0 || len(checksums) > library.MaxLibraryFileCount {
		return nil, errors.New("Manifesto de checksums inválido.")
	}
	for path, hash := range checksums {
		digest, err := hex.DecodeString(hash)
		format := strings.TrimPrefix(path, "formatos/")
		if err != nil || len(digest) != 32 || !library.IsInstructionPath(path) ||
			(path != library.BaseDocument && (!strings.HasPrefix(path, "formatos/") || strings.Contains(format, "/") || !strings.HasSuffix(format, ".md"))) {
			return nil, errors.New("Manifesto de checksums inválido.")
		}
	}
	return checksums, nil
}
