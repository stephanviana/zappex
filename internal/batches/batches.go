package batches

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"flashflow/internal/security"
	"github.com/google/uuid"
)

// BatchStore coordinates persistent Flow project creation batches per client.
type BatchStore struct {
	db *sql.DB
}

// NewBatchStore constructs a BatchStore bound to the database.
func NewBatchStore(database *sql.DB) *BatchStore {
	return &BatchStore{db: database}
}

// AssertBatchDispatchOpen verifies the dispatch attached to batchID has not been closed.
func AssertBatchDispatchOpen(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, batchID string) error {
	var closedAt sql.NullInt64
	err := q.QueryRowContext(ctx,
		`SELECT c.closed_at
		 FROM order_dispatches d
		 JOIN dispatch_closures c ON c.dispatch_id = d.dispatch_id
		 WHERE d.batch_id = ?`,
		batchID,
	).Scan(&closedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return security.Conflict("Este grupo já foi encerrado e não aceita novas operações.")
}

// Prepare creates or returns an existing batch record owned by clientID.
func (s *BatchStore) Prepare(ctx context.Context, clientID string, draft BatchDraft, nowMs int64) (BatchReply, error) {
	if _, err := uuid.Parse(draft.ID); err != nil {
		return BatchReply{}, security.BadRequest("ID de lote inválido.")
	}
	name := strings.TrimSpace(draft.Name)
	if name == "" || len(name) > 120 {
		return BatchReply{}, security.BadRequest("Nome de lote inválido.")
	}
	if draft.Mode != "new-project" {
		return BatchReply{}, security.BadRequest("Modo de criação de projeto inválido.")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return BatchReply{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := AssertBatchDispatchOpen(ctx, tx, draft.ID); err != nil {
		return BatchReply{}, err
	}
	existing, ownerID, err := findBatchRow(ctx, tx, draft.ID)
	if err == nil {
		if ownerID != clientID {
			return BatchReply{}, security.Forbidden("O lote pertence a outro cliente autorizado.")
		}
		_ = tx.Commit()
		return BatchReply{Batch: existing}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return BatchReply{}, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO flow_batches (id, client_id, name, mode, status, project_id, project_title, creation_attempt_id, revision, created_at, updated_at)
		 VALUES (?, ?, ?, ?, 'draft', NULL, NULL, NULL, 0, ?, ?)`,
		draft.ID, clientID, name, draft.Mode, nowMs, nowMs,
	); err != nil {
		return BatchReply{}, err
	}
	if err := tx.Commit(); err != nil {
		return BatchReply{}, err
	}
	return BatchReply{
		Batch: Batch{
			ID:        draft.ID,
			Name:      name,
			Mode:      draft.Mode,
			Status:    "draft",
			Revision:  0,
			CreatedAt: nowMs,
			UpdatedAt: nowMs,
		},
	}, nil
}

// ClaimCreation attempts to transition a 'draft' batch to 'creating' if queue is running.
func (s *BatchStore) ClaimCreation(ctx context.Context, clientID, batchID string, expectedRevision int, nowMs int64) (BatchReply, error) {
	if _, err := uuid.Parse(batchID); err != nil {
		return BatchReply{}, security.BadRequest("ID de lote inválido.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return BatchReply{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := AssertBatchDispatchOpen(ctx, tx, batchID); err != nil {
		return BatchReply{}, err
	}
	batch, ownerID, err := findBatchRow(ctx, tx, batchID)
	if errors.Is(err, sql.ErrNoRows) {
		return BatchReply{}, security.NotFound("Lote não encontrado.")
	}
	if err != nil {
		return BatchReply{}, err
	}
	if ownerID != clientID {
		return BatchReply{}, security.Forbidden("O lote pertence a outro cliente autorizado.")
	}
	if batch.Revision != expectedRevision {
		return BatchReply{}, security.Conflict("A revisão do lote mudou. Recarregue o estado.")
	}

	var running int
	_ = tx.QueryRowContext(ctx, `SELECT running FROM queue_controls WHERE client_id=?`, clientID).Scan(&running)
	if running != 1 || batch.Status != "draft" {
		_ = tx.Commit()
		return BatchReply{Batch: batch}, nil
	}

	attemptID := uuid.NewString()
	res, err := tx.ExecContext(ctx,
		`UPDATE flow_batches
		 SET status='creating', creation_attempt_id=?, revision=revision+1, updated_at=?
		 WHERE id=? AND client_id=? AND status='draft' AND revision=?`,
		attemptID, nowMs, batchID, clientID, expectedRevision,
	)
	if err != nil {
		return BatchReply{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return BatchReply{}, err
	}
	if affected == 0 {
		return BatchReply{}, security.Conflict("Não foi possível reservar a criação do lote.")
	}
	updated, _, err := findBatchRow(ctx, tx, batchID)
	if err != nil {
		return BatchReply{}, err
	}
	if err := tx.Commit(); err != nil {
		return BatchReply{}, err
	}
	return BatchReply{Batch: updated, AttemptID: attemptID}, nil
}

// SettleCreation settles a 'creating' batch into ready, draft (not-created), or uncertain.
func (s *BatchStore) SettleCreation(ctx context.Context, clientID string, action BatchAction, nowMs int64) (BatchReply, error) {
	if _, err := uuid.Parse(action.ID); err != nil {
		return BatchReply{}, security.BadRequest("ID de lote inválido.")
	}
	if _, err := uuid.Parse(action.AttemptID); err != nil {
		return BatchReply{}, security.BadRequest("attemptId inválido.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return BatchReply{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := AssertBatchDispatchOpen(ctx, tx, action.ID); err != nil {
		return BatchReply{}, err
	}
	var currentStatus string
	var currentAttempt sql.NullString
	var ownerID string
	err = tx.QueryRowContext(ctx,
		`SELECT client_id, status, creation_attempt_id FROM flow_batches WHERE id=?`,
		action.ID,
	).Scan(&ownerID, &currentStatus, &currentAttempt)
	if errors.Is(err, sql.ErrNoRows) {
		return BatchReply{}, security.NotFound("Lote não encontrado.")
	}
	if err != nil {
		return BatchReply{}, err
	}
	if ownerID != clientID {
		return BatchReply{}, security.Forbidden("O lote pertence a outro cliente autorizado.")
	}
	if currentStatus != "creating" || !currentAttempt.Valid || currentAttempt.String != action.AttemptID {
		return BatchReply{}, security.Conflict("A tentativa de criação do lote não está ativa.")
	}

	switch action.Outcome {
	case "ready":
		if _, err := uuid.Parse(action.ProjectID); err != nil {
			return BatchReply{}, security.BadRequest("projectId inválido.")
		}
		title := strings.TrimSpace(action.ProjectTitle)
		if len(title) > 160 {
			title = title[:160]
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE flow_batches
			 SET status='ready', project_id=?, project_title=?, creation_attempt_id=NULL, revision=revision+1, updated_at=?
			 WHERE id=?`,
			action.ProjectID, nullableString(title), nowMs, action.ID,
		); err != nil {
			return BatchReply{}, err
		}
	case "not-created":
		if _, err := tx.ExecContext(ctx,
			`UPDATE flow_batches
			 SET status='draft', creation_attempt_id=NULL, revision=revision+1, updated_at=?
			 WHERE id=?`,
			nowMs, action.ID,
		); err != nil {
			return BatchReply{}, err
		}
	case "uncertain":
		if _, err := tx.ExecContext(ctx, `UPDATE queue_controls SET running=0,operator_paused=1 WHERE client_id=?`, clientID); err != nil {
			return BatchReply{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE flow_batches
			 SET status='uncertain', revision=revision+1, updated_at=?
			 WHERE id=?`,
			nowMs, action.ID,
		); err != nil {
			return BatchReply{}, err
		}
	default:
		return BatchReply{}, security.BadRequest("Desfecho de criação de lote inválido.")
	}

	updated, _, err := findBatchRow(ctx, tx, action.ID)
	if err != nil {
		return BatchReply{}, err
	}
	if err := tx.Commit(); err != nil {
		return BatchReply{}, err
	}
	return BatchReply{Batch: updated}, nil
}

// ResetUncertain returns an 'uncertain' batch back to 'draft' after operator review.
func (s *BatchStore) ResetUncertain(ctx context.Context, clientID, batchID string, expectedRevision int, nowMs int64) (BatchReply, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return BatchReply{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := AssertBatchDispatchOpen(ctx, tx, batchID); err != nil {
		return BatchReply{}, err
	}
	batch, ownerID, err := findBatchRow(ctx, tx, batchID)
	if errors.Is(err, sql.ErrNoRows) {
		return BatchReply{}, security.NotFound("Lote não encontrado.")
	}
	if err != nil {
		return BatchReply{}, err
	}
	if ownerID != clientID {
		return BatchReply{}, security.Forbidden("O lote pertence a outro cliente autorizado.")
	}
	if batch.Status != "uncertain" || batch.Revision != expectedRevision {
		return BatchReply{}, security.Conflict("O lote não está em estado incerto na revisão informada.")
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE flow_batches SET status='draft', creation_attempt_id=NULL, revision=revision+1, updated_at=? WHERE id=?`,
		nowMs, batchID,
	); err != nil {
		return BatchReply{}, err
	}
	updated, _, err := findBatchRow(ctx, tx, batchID)
	if err != nil {
		return BatchReply{}, err
	}
	if err := tx.Commit(); err != nil {
		return BatchReply{}, err
	}
	return BatchReply{Batch: updated}, nil
}

// Handle dispatches a BatchAction request received over POST /api/batches.
func (s *BatchStore) Handle(ctx context.Context, clientID string, action BatchAction, nowMs int64) (BatchReply, error) {
	switch action.Action {
	case "prepare":
		if action.Draft == nil {
			return BatchReply{}, security.BadRequest("draft é obrigatório.")
		}
		return s.Prepare(ctx, clientID, *action.Draft, nowMs)
	case "claim":
		if action.ExpectedRevision == nil {
			return BatchReply{}, security.BadRequest("expectedRevision é obrigatório.")
		}
		return s.ClaimCreation(ctx, clientID, action.ID, *action.ExpectedRevision, nowMs)
	case "settle":
		return s.SettleCreation(ctx, clientID, action, nowMs)
	case "reset":
		if action.ExpectedRevision == nil {
			return BatchReply{}, security.BadRequest("expectedRevision é obrigatório.")
		}
		return s.ResetUncertain(ctx, clientID, action.ID, *action.ExpectedRevision, nowMs)
	default:
		return BatchReply{}, security.BadRequest("Ação de lote inválida.")
	}
}

// List returns all batches belonging to clientID ordered newest first.
func (s *BatchStore) List(ctx context.Context, clientID string) ([]Batch, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, mode, status, project_id, project_title, revision, created_at, updated_at
		 FROM flow_batches WHERE client_id=? ORDER BY created_at DESC`,
		clientID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Batch{}
	for rows.Next() {
		var b Batch
		var projID, projTitle sql.NullString
		if err := rows.Scan(&b.ID, &b.Name, &b.Mode, &b.Status, &projID, &projTitle, &b.Revision, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		if projID.Valid {
			v := projID.String
			b.ProjectID = &v
		}
		if projTitle.Valid {
			v := projTitle.String
			b.ProjectTitle = &v
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func findBatchRow(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (Batch, string, error) {
	var b Batch
	var ownerID string
	var projID, projTitle sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT client_id, id, name, mode, status, project_id, project_title, revision, created_at, updated_at
		 FROM flow_batches WHERE id=?`,
		id,
	).Scan(&ownerID, &b.ID, &b.Name, &b.Mode, &b.Status, &projID, &projTitle, &b.Revision, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return Batch{}, "", err
	}
	if projID.Valid {
		v := projID.String
		b.ProjectID = &v
	}
	if projTitle.Valid {
		v := projTitle.String
		b.ProjectTitle = &v
	}
	return b, ownerID, nil
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
