package materials

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	MaterialLimit      int64 = 8 * 1024 * 1024
	VideoMaterialLimit int64 = 64 * 1024 * 1024
)

type Material struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Available bool   `json:"available"`
}

type CleanupResult struct {
	Removed int   `json:"removed"`
	Bytes   int64 `json:"bytes"`
}

type CodedError struct {
	Code    int
	Message string
}

func (e *CodedError) Error() string { return e.Message }

func errCoded(code int, msg string) error {
	return &CodedError{Code: code, Message: msg}
}

func ValidateFilename(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	count := utf8.RuneCountInString(name)
	if count < 1 || count > 180 {
		return "", errCoded(400, "Nome de arquivo inválido.")
	}
	for _, r := range name {
		if r < 32 || r == '/' || r == '\\' {
			return "", errCoded(400, "Nome de arquivo inválido.")
		}
	}
	return name, nil
}

func DetectMIME(prefix []byte, name string) (string, error) {
	if len(prefix) >= 8 && bytes.Equal(prefix[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		return "image/png", nil
	}
	if len(prefix) >= 3 && prefix[0] == 255 && prefix[1] == 216 && prefix[2] == 255 {
		return "image/jpeg", nil
	}
	if len(prefix) >= 12 && string(prefix[:4]) == "RIFF" && string(prefix[8:12]) == "WEBP" {
		return "image/webp", nil
	}
	if len(prefix) >= 5 && string(prefix[:5]) == "%PDF-" {
		return "application/pdf", nil
	}
	if isMP4(prefix, name) {
		return "video/mp4", nil
	}
	ext := strings.ToLower(filepath.Ext(name))
	if (ext == ".txt" || ext == ".md" || ext == ".json") && !bytes.Contains(prefix, []byte{0}) {
		if ext == ".json" {
			return "application/json", nil
		}
		return "text/plain", nil
	}
	return "", errCoded(400, "Use JPEG, PNG, WebP, PDF, TXT, Markdown, JSON ou vídeo MP4.")
}

func isMP4(prefix []byte, name string) bool {
	if !strings.EqualFold(filepath.Ext(name), ".mp4") || len(prefix) < 16 {
		return false
	}
	if string(prefix[4:8]) != "ftyp" {
		return false
	}
	boxSize := binary.BigEndian.Uint32(prefix[0:4])
	if boxSize < 16 || int(boxSize) > len(prefix) {
		return false
	}
	tail := prefix[8:]
	for _, brand := range []string{"isom", "iso2", "mp41", "mp42", "avc1", "dash", "M4V "} {
		if bytes.Contains(tail, []byte(brand)) {
			return true
		}
	}
	return false
}

func ensureSafeRoot(directory string) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return errCoded(409, "Armazenamento de materiais inválido.")
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errCoded(409, "Armazenamento de materiais inválido.")
	}
	return nil
}

func Import(ctx context.Context, database *sql.DB, directory string, reader io.Reader, rawName string) (Material, error) {
	name, err := ValidateFilename(rawName)
	if err != nil {
		return Material{}, err
	}
	if err := ensureSafeRoot(directory); err != nil {
		return Material{}, err
	}
	limit := MaterialLimit
	if strings.EqualFold(filepath.Ext(name), ".mp4") {
		limit = VideoMaterialLimit
	}
	tempPath := filepath.Join(directory, "."+uuid.NewString()+".upload")
	tempFile, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Material{}, errCoded(500, "Não foi possível preparar a importação do material.")
	}
	cleanupTemp := true
	defer func() {
		tempFile.Close()
		if cleanupTemp {
			_ = os.Remove(tempPath)
		}
	}()

	hasher := sha256.New()
	var prefix []byte
	var size int64
	buffer := make([]byte, 32*1024)
	for {
		n, readErr := reader.Read(buffer)
		if n > 0 {
			size += int64(n)
			if size > limit {
				return Material{}, errCoded(413, "Use até 8 MB por imagem/documento ou 64 MB por vídeo MP4.")
			}
			chunk := buffer[:n]
			if _, werr := tempFile.Write(chunk); werr != nil {
				return Material{}, errCoded(500, "Falha ao gravar o material local.")
			}
			_, _ = hasher.Write(chunk)
			if len(prefix) < 512 {
				need := 512 - len(prefix)
				if n < need {
					need = n
				}
				prefix = append(prefix, chunk[:need]...)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return Material{}, errCoded(400, "Leitura do material interrompida.")
		}
	}
	if err := tempFile.Close(); err != nil {
		return Material{}, errCoded(500, "Falha ao concluir a gravação do material.")
	}
	if size == 0 {
		return Material{}, errCoded(400, "O material está vazio.")
	}
	mime, err := DetectMIME(prefix, name)
	if err != nil {
		return Material{}, err
	}
	if mime != "video/mp4" && size > MaterialLimit {
		return Material{}, errCoded(413, "Imagens e documentos devem ter até 8 MB.")
	}
	sum := hex.EncodeToString(hasher.Sum(nil))

	existing, err := ByHash(ctx, database, sum)
	if err != nil {
		return Material{}, err
	}
	targetPath := filepath.Join(directory, sum)
	if err := os.Link(tempPath, targetPath); err != nil && !errors.Is(err, os.ErrExist) {
		return Material{}, errCoded(500, "Não foi possível salvar o arquivo do material.")
	}
	_ = os.Remove(tempPath)
	cleanupTemp = false

	if existing != nil {
		return preserveExisting(ctx, database, existing.ID)
	}
	return insertMaterial(ctx, database, name, mime, size, sum)
}

func preserveExisting(ctx context.Context, database *sql.DB, id string) (Material, error) {
	if _, err := database.ExecContext(ctx, "UPDATE materials SET state='available', created_at=? WHERE id=?", time.Now().UnixMilli(), id); err != nil {
		return Material{}, errCoded(500, "Falha ao atualizar material existente.")
	}
	return Get(ctx, database, id)
}

func insertMaterial(ctx context.Context, database *sql.DB, name, mime string, size int64, sha string) (Material, error) {
	id := uuid.NewString()
	_, err := database.ExecContext(
		ctx,
		"INSERT INTO materials (id, name, mime, size, sha256, created_at, state) VALUES (?, ?, ?, ?, ?, ?, 'available')",
		id, name, mime, size, sha, time.Now().UnixMilli(),
	)
	if err != nil {
		return Material{}, errCoded(500, "Falha ao registrar material no banco local.")
	}
	return Get(ctx, database, id)
}

func Get(ctx context.Context, database *sql.DB, id string) (Material, error) {
	var mat Material
	var state string
	err := database.QueryRowContext(
		ctx,
		"SELECT id, name, mime, size, sha256, state FROM materials WHERE id=?",
		id,
	).Scan(&mat.ID, &mat.Name, &mat.MIME, &mat.Size, &mat.SHA256, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return Material{}, errCoded(404, "Material não encontrado.")
	}
	if err != nil {
		return Material{}, errCoded(500, "Erro ao consultar material.")
	}
	mat.Available = state == "available"
	return mat, nil
}

func ByHash(ctx context.Context, database *sql.DB, sha string) (*Material, error) {
	var id, state string
	err := database.QueryRowContext(ctx, "SELECT id, state FROM materials WHERE sha256=?", sha).Scan(&id, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, errCoded(500, "Erro ao consultar material por hash.")
	}
	if state == "deleting" {
		return nil, errCoded(409, "Material em limpeza. Tente importar novamente após a conclusão.")
	}
	mat, err := Get(ctx, database, id)
	if err != nil {
		return nil, err
	}
	return &mat, nil
}

func OpenFile(ctx context.Context, database *sql.DB, directory, id string) (Material, *os.File, error) {
	mat, err := Get(ctx, database, id)
	if err != nil {
		return Material{}, nil, err
	}
	if !mat.Available {
		return Material{}, nil, errCoded(410, "Material removido. Importe a referência novamente para uma nova preparação.")
	}
	if err := ensureSafeRoot(directory); err != nil {
		return Material{}, nil, err
	}
	filename := filepath.Join(directory, mat.SHA256)
	stat, err := os.Lstat(filename)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode()&os.ModeSymlink != 0 || stat.Size() != mat.Size {
		return Material{}, nil, errCoded(409, "Cópia do material indisponível no armazenamento local.")
	}
	file, err := os.Open(filename)
	if err != nil {
		return Material{}, nil, errCoded(409, "Cópia do material indisponível no armazenamento local.")
	}
	return mat, file, nil
}

func Candidates(ctx context.Context, database *sql.DB, nowMs int64) ([]Material, error) {
	cutoff := nowMs - 86_400_000
	rows, err := database.QueryContext(ctx, `SELECT m.id FROM materials m WHERE m.state IN ('available','deleting')
		AND (m.created_at < ? OR EXISTS (SELECT 1 FROM order_materials om WHERE om.material_id=m.id))
		AND NOT EXISTS (SELECT 1 FROM order_materials om JOIN production_orders o ON o.id=om.order_id
		 WHERE om.material_id=m.id AND o.state!='cancelled' AND NOT (
		  o.state='dispatched' AND EXISTS (SELECT 1 FROM order_dispatches d WHERE d.order_id=o.id)
		  AND NOT EXISTS (SELECT 1 FROM order_dispatches d JOIN dispatch_commands c ON c.id=d.dispatch_id
			WHERE d.order_id=o.id AND c.state!='queued')
		  AND NOT EXISTS (SELECT 1 FROM order_dispatches d WHERE d.order_id=o.id AND NOT EXISTS
			(SELECT 1 FROM queue_tasks q WHERE q.batch_id=d.batch_id))
		  AND NOT EXISTS (SELECT 1 FROM order_dispatches d JOIN queue_tasks q ON q.batch_id=d.batch_id
			WHERE d.order_id=o.id AND q.state!='completed')
		  AND NOT EXISTS (SELECT 1 FROM order_dispatches d JOIN dispatch_commands c ON c.id=d.dispatch_id
			WHERE d.order_id=o.id AND (SELECT COUNT(*) FROM queue_tasks q WHERE q.batch_id=d.batch_id)
			  != json_array_length(c.body,'$.manifest.tasks'))
		 )) ORDER BY m.created_at, m.id`, cutoff)
	if err != nil {
		return nil, errCoded(500, "Falha ao listar materiais elegíveis para limpeza.")
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errCoded(500, "Falha ao ler candidato de limpeza.")
		}
		ids = append(ids, id)
	}
	if rows.Err() != nil {
		return nil, errCoded(500, "Falha ao consultar candidatos de limpeza.")
	}
	out := make([]Material, 0, len(ids))
	for _, id := range ids {
		mat, err := Get(ctx, database, id)
		if err != nil {
			return nil, err
		}
		out = append(out, mat)
	}
	return out, nil
}

func Cleanup(ctx context.Context, database *sql.DB, directory string, ids []string) (CleanupResult, error) {
	if err := ensureSafeRoot(directory); err != nil {
		return CleanupResult{}, err
	}
	candidates, err := Candidates(ctx, database, time.Now().UnixMilli())
	if err != nil {
		return CleanupResult{}, err
	}
	byID := make(map[string]Material, len(candidates))
	for _, c := range candidates {
		byID[c.ID] = c
	}
	var result CleanupResult
	for _, id := range ids {
		candidate, ok := byID[id]
		if !ok {
			continue
		}
		if _, err := database.ExecContext(ctx, "UPDATE materials SET state='deleting' WHERE id=?", id); err != nil {
			return result, errCoded(500, "Falha ao marcar material para limpeza.")
		}
		target := filepath.Join(directory, candidate.SHA256)
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return result, errCoded(409, "Não foi possível remover a cópia local. Tente a limpeza novamente.")
		}
		if _, err := database.ExecContext(ctx, "UPDATE materials SET state='deleted' WHERE id=?", id); err != nil {
			return result, errCoded(500, "Falha ao concluir limpeza do material.")
		}
		result.Removed++
		result.Bytes += candidate.Size
	}
	return result, nil
}
