package batches

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

// DispatchStore manages persisted dispatch_commands and status updates from flow-mcp.
type DispatchStore struct {
	db *sql.DB
}

// NewDispatchStore constructs a DispatchStore bound to SQLite.
func NewDispatchStore(database *sql.DB) *DispatchStore {
	return &DispatchStore{db: database}
}

// InsertTx writes a new dispatch_commands row inside an active SQLite transaction.
func InsertTx(ctx context.Context, tx *sql.Tx, cmd DispatchCommand, state, message string, createdAt int64) (StoredDispatch, error) {
	if err := ValidateDispatchCommand(cmd); err != nil {
		return StoredDispatch{}, err
	}
	bodyBytes, err := MarshalCompact(cmd)
	if err != nil {
		return StoredDispatch{}, err
	}
	sum := sha256.Sum256(bodyBytes)
	bodyHash := hex.EncodeToString(sum[:])

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO dispatch_commands (id, client_id, body, body_hash, state, message, created_at, failure)
		 VALUES (?, ?, ?, ?, ?, ?, ?, NULL)`,
		cmd.ID, cmd.ClientID, string(bodyBytes), bodyHash, state, message, createdAt,
	); err != nil {
		return StoredDispatch{}, err
	}
	return StoredDispatch{
		ID:        cmd.ID,
		ClientID:  cmd.ClientID,
		Command:   cmd,
		Body:      string(bodyBytes),
		BodyHash:  bodyHash,
		State:     state,
		Message:   message,
		CreatedAt: createdAt,
	}, nil
}

// ValidateDispatchCommand enforces dispatchCommandSchema structural and authorization bounds.
func ValidateDispatchCommand(cmd DispatchCommand) error {
	if cmd.Version != 1 || cmd.Source != "managed" {
		return security.BadRequest("Comando de despacho inválido.")
	}
	if _, err := uuid.Parse(cmd.ID); err != nil {
		return security.BadRequest("ID de despacho inválido.")
	}
	if _, err := uuid.Parse(cmd.ClientID); err != nil {
		return security.BadRequest("clientId inválido.")
	}
	if strings.TrimSpace(cmd.Name) == "" || len(cmd.Name) > 120 {
		return security.BadRequest("Nome de despacho inválido.")
	}
	if cmd.Manifest.Version != 1 || len(cmd.Manifest.Tasks) == 0 || len(cmd.Manifest.Tasks) > 20 {
		return security.BadRequest("Manifesto de despacho inválido.")
	}
	if _, err := uuid.Parse(cmd.Manifest.ID); err != nil {
		return security.BadRequest("ID de manifesto inválido.")
	}
	seenIDs := make(map[string]struct{}, len(cmd.Manifest.Tasks))
	refSet := make(map[string]struct{}, len(cmd.References))
	for _, ref := range cmd.References {
		if _, dup := refSet[ref.Path]; dup {
			return security.BadRequest("Referência duplicada no despacho.")
		}
		refSet[ref.Path] = struct{}{}
	}
	reqRefs := make(map[string]struct{})
	expectedImages := 0
	for _, task := range cmd.Manifest.Tasks {
		if _, err := uuid.Parse(task.ID); err != nil {
			return security.BadRequest("ID de take inválido.")
		}
		if _, dup := seenIDs[task.ID]; dup {
			return security.BadRequest("IDs de takes duplicados.")
		}
		seenIDs[task.ID] = struct{}{}
		if strings.TrimSpace(task.Original.ImagePrompt) == "" || strings.TrimSpace(task.Original.VideoPrompt) == "" {
			return security.BadRequest("Prompts obrigatórios ausentes no take.")
		}
		if _, ok := refSet[task.Reference]; !ok {
			return security.BadRequest("Referência do take não está autorizada no despacho.")
		}
		reqRefs[task.Reference] = struct{}{}
		if task.ReuseImageFrom == "" {
			expectedImages++
		}
	}
	if len(reqRefs) != len(refSet) {
		return security.BadRequest("Todas as referências do despacho devem ser referenciadas pelos takes.")
	}
	auth := cmd.Authorization
	if auth.ApprovedAt <= 0 || auth.ExpiresAt <= auth.ApprovedAt || auth.ExpiresAt-auth.ApprovedAt > 86_400_000 {
		return security.BadRequest("Janela de autorização do despacho inválida.")
	}
	if auth.ImageGenerations != expectedImages || auth.VideoGenerations != len(cmd.Manifest.Tasks) {
		return security.BadRequest("Contagem de gerações autorizadas não corresponde ao manifesto.")
	}
	return nil
}

// ListOpenForClient returns non-closed dispatch records for the authenticated executor.
func (s *DispatchStore) ListOpenForClient(ctx context.Context, clientID string) ([]DispatchRecord, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT d.body, d.state, d.message
		 FROM dispatch_current_commands d
		 WHERE d.client_id=?
		   AND NOT EXISTS (SELECT 1 FROM dispatch_closures c WHERE c.dispatch_id = d.id)
		 ORDER BY d.created_at ASC
		 LIMIT 100`,
		clientID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := []DispatchRecord{}
	for rows.Next() {
		var bodyStr, state, msg string
		if err := rows.Scan(&bodyStr, &state, &msg); err != nil {
			return nil, err
		}
		var cmd DispatchCommand
		if err := json.Unmarshal([]byte(bodyStr), &cmd); err != nil {
			return nil, err
		}
		records = append(records, DispatchRecord{
			Command: cmd,
			State:   state,
			Message: msg,
		})
	}
	return records, rows.Err()
}

// Find reads a full stored dispatch row by ID.
func (s *DispatchStore) Find(ctx context.Context, dispatchID string) (StoredDispatch, error) {
	var rec StoredDispatch
	var failureRaw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, client_id, body, body_hash, state, message, created_at, failure
		 FROM dispatch_current_commands WHERE id=?`,
		dispatchID,
	).Scan(&rec.ID, &rec.ClientID, &rec.Body, &rec.BodyHash, &rec.State, &rec.Message, &rec.CreatedAt, &failureRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return StoredDispatch{}, security.NotFound("Despacho não encontrado.")
	}
	if err != nil {
		return StoredDispatch{}, err
	}
	if err := json.Unmarshal([]byte(rec.Body), &rec.Command); err != nil {
		return StoredDispatch{}, err
	}
	if failureRaw.Valid && failureRaw.String != "" {
		var f DispatchFailure
		if err := json.Unmarshal([]byte(failureRaw.String), &f); err == nil {
			rec.Failure = &f
		}
	}
	var c ClosureRecord
	cerr := s.db.QueryRowContext(ctx,
		`SELECT dispatch_id, review_hash, preparation_hash, note, closed_at FROM dispatch_closures WHERE dispatch_id=?`,
		dispatchID,
	).Scan(&c.DispatchID, &c.ReviewHash, &c.PreparationHash, &c.Note, &c.ClosedAt)
	if cerr == nil {
		rec.Closure = &c
	} else if !errors.Is(cerr, sql.ErrNoRows) {
		return StoredDispatch{}, cerr
	}
	return rec, nil
}

// Update handles status transitions posted by flow-mcp on POST /api/dispatch.
func (s *DispatchStore) Update(ctx context.Context, clientID string, upd DispatchUpdate) (DispatchRecord, error) {
	if _, err := uuid.Parse(upd.ID); err != nil {
		return DispatchRecord{}, security.BadRequest("ID de despacho inválido.")
	}
	if upd.State != "pending" && upd.State != "queued" && upd.State != "blocked" {
		return DispatchRecord{}, security.BadRequest("Estado de despacho inválido.")
	}
	if len(upd.Message) > 300 {
		upd.Message = upd.Message[:300]
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DispatchRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var ownerID, bodyStr, currentState string
	err = tx.QueryRowContext(ctx,
		`SELECT client_id, body, state FROM dispatch_current_commands WHERE id=?`,
		upd.ID,
	).Scan(&ownerID, &bodyStr, &currentState)
	if errors.Is(err, sql.ErrNoRows) {
		return DispatchRecord{}, security.NotFound("Despacho não encontrado.")
	}
	if err != nil {
		return DispatchRecord{}, err
	}
	if ownerID != clientID {
		return DispatchRecord{}, security.Forbidden("O despacho pertence a outro executor.")
	}
	var closed int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM dispatch_closures WHERE dispatch_id=?`, upd.ID).Scan(&closed); err != nil {
		return DispatchRecord{}, err
	}
	if closed > 0 {
		return DispatchRecord{}, security.Conflict("Despacho encerrado não aceita alterações.")
	}
	if currentState == "queued" && upd.State != "queued" {
		return DispatchRecord{}, security.Conflict("Um despacho já enfileirado não pode recuar de estado.")
	}

	var failureArg any
	if upd.Failure != nil {
		encoded, err := MarshalCompact(upd.Failure)
		if err != nil {
			return DispatchRecord{}, err
		}
		failureArg = string(encoded)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE dispatch_commands SET state=?, message=?, failure=? WHERE id=?`,
		upd.State, upd.Message, failureArg, upd.ID,
	); err != nil {
		return DispatchRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return DispatchRecord{}, err
	}

	var cmd DispatchCommand
	if err := json.Unmarshal([]byte(bodyStr), &cmd); err != nil {
		return DispatchRecord{}, err
	}
	return DispatchRecord{Command: cmd, State: upd.State, Message: upd.Message}, nil
}
