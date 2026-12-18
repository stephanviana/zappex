package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

// FlowRevisionRecord mirrors one row in queue_flow_revisions.
type FlowRevisionRecord struct {
	ID            string          `json:"id"`
	TaskID        string          `json:"taskId"`
	BaseAttemptID string          `json:"baseAttemptId"`
	TaskRevision  int             `json:"taskRevision"`
	InputHash     string          `json:"inputHash"`
	Content       RevisionContent `json:"content"`
	ContentHash   string          `json:"contentHash"`
	SourceImage   SourceImage     `json:"sourceImage"`
	CreatedAt     int64           `json:"createdAt"`
	ApprovedAt    *int64          `json:"approvedAt"`
	ReplacementID *string         `json:"replacementTaskId,omitempty"`
}

// TakeRevisionSubmission holds updated prompts submitted for a take revision.
type RevisionContent struct {
	batches.OriginalPrompts
	Reason string `json:"reason"`
}

type TakeRevisionSubmission struct {
	Content          *RevisionContent        `json:"content,omitempty"`
	RequestID        string                  `json:"requestId"`
	ExpectedRevision int                     `json:"expectedRevision"`
	Original         batches.OriginalPrompts `json:"original"`
}

// FlowRevisionStore prepares and approves take copy/video prompt revisions while preserving history.
type FlowRevisionStore struct {
	q *QueueDatabase
}

// NewFlowRevisionStore constructs a FlowRevisionStore.
func NewFlowRevisionStore(q *QueueDatabase) *FlowRevisionStore {
	return &FlowRevisionStore{q: q}
}

// Prepare creates a revision record for a failed (retry-in-place) or completed (replacement task) take.
func (s *FlowRevisionStore) Prepare(
	ctx context.Context,
	taskID string,
	sub TakeRevisionSubmission,
	approveImmediately bool,
	startQueue bool,
	nowMs int64,
) (FlowRevisionRecord, error) {
	if _, err := uuid.Parse(taskID); err != nil {
		return FlowRevisionRecord{}, security.BadRequest("taskId inválido.")
	}
	if _, err := uuid.Parse(sub.RequestID); err != nil {
		return FlowRevisionRecord{}, security.BadRequest("requestId inválido.")
	}
	task, err := s.q.GetTask(ctx, taskID)
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	content, err := revisionContent(ctx, s.q.DB(), task, sub)
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	if task.Revision != sub.ExpectedRevision {
		return FlowRevisionRecord{}, security.Conflict("A revisão do take mudou. Consulte novamente.")
	}
	if task.State != "failed" && task.State != "completed" {
		return FlowRevisionRecord{}, security.Conflict("Revisão exige take com falha confirmada ou concluído.")
	}
	if err := batches.AssertBatchDispatchOpen(ctx, s.q.DB(), task.BatchID); err != nil {
		return FlowRevisionRecord{}, err
	}

	if task.State == "completed" {
		if err := s.assertCompletedRevisionWindow(ctx, s.q.DB(), task.ClientID); err != nil {
			return FlowRevisionRecord{}, err
		}
	} else {
		hasVid, err := HasVideoLocationCheckpoint(ctx, s.q.DB(), taskID)
		if err != nil {
			return FlowRevisionRecord{}, err
		}
		if hasVid {
			return FlowRevisionRecord{}, security.Conflict("Vídeo já localizado impede nova revisão de geração.")
		}
	}

	attempts, err := s.q.ListAttempts(ctx, taskID)
	if err != nil || len(attempts) == 0 {
		return FlowRevisionRecord{}, security.Conflict("Tentativa base não encontrada.")
	}
	baseAttemptID := attempts[len(attempts)-1].ID

	srcImg, err := s.resolveConfirmedImage(ctx, task)
	if err != nil {
		return FlowRevisionRecord{}, err
	}

	contentHash, err := HashJSON(content)
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	contentRaw, err := batches.MarshalCompact(content)
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	srcImgRaw, err := batches.MarshalCompact(srcImg)
	if err != nil {
		return FlowRevisionRecord{}, err
	}

	revID := uuid.NewString()
	if _, err := s.q.DB().ExecContext(ctx,
		`INSERT INTO queue_flow_revisions
		 (id, task_id, base_attempt_id, task_revision, input_hash, content, content_hash, source_image, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		revID, task.ID, baseAttemptID, task.Revision, task.InputHash, string(contentRaw), contentHash, string(srcImgRaw), nowMs,
	); err != nil {
		return FlowRevisionRecord{}, err
	}

	if approveImmediately {
		return s.Approve(ctx, taskID, revID, sub.RequestID, startQueue, nowMs)
	}
	return s.Get(ctx, revID)
}

// Approve activates a prepared revision: requeues failed takes in-place or creates a linked replacement for completed takes.
func (s *FlowRevisionStore) Approve(ctx context.Context, taskID, revisionID, requestID string, startQueue bool, nowMs int64) (FlowRevisionRecord, error) {
	if _, err := uuid.Parse(revisionID); err != nil {
		return FlowRevisionRecord{}, security.BadRequest("revisionId inválido.")
	}
	if _, err := uuid.Parse(requestID); err != nil {
		return FlowRevisionRecord{}, security.BadRequest("requestId inválido.")
	}

	rec, err := s.Get(ctx, revisionID)
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	if rec.TaskID != taskID {
		return FlowRevisionRecord{}, security.BadRequest("Revisão não pertence ao take informado.")
	}
	if rec.ApprovedAt != nil {
		return rec, nil
	}

	task, err := s.q.GetTask(ctx, taskID)
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	if task.Revision != rec.TaskRevision || task.InputHash != rec.InputHash {
		return FlowRevisionRecord{}, security.Conflict("O estado do take mudou após o preparo da revisão.")
	}
	if err := batches.AssertBatchDispatchOpen(ctx, s.q.DB(), task.BatchID); err != nil {
		return FlowRevisionRecord{}, err
	}

	tx, err := s.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var replacementID string
	if task.State == "failed" {
		if task.Input.Flow == nil {
			return FlowRevisionRecord{}, security.BadRequest("Configuração do Flow ausente no take.")
		}
		nextInput := task.Input
		nextInput.Original = rec.Content.OriginalPrompts
		nextInput.MaxAttempts = task.AttemptCount + 1
		nextInput.Flow.Approval.ImageGenerations = 0
		nextInput.Flow.Approval.VideoGenerations = 1
		nextInput.Flow.Approval.ApprovedAt = nowMs
		rawNext, err := batches.MarshalCompact(nextInput)
		if err != nil {
			return FlowRevisionRecord{}, err
		}
		nextHash, err := HashJSON(nextInput)
		if err != nil {
			return FlowRevisionRecord{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO queue_flow_retry_authorizations (task_id, attempt_number, input_hash, request_id, approved_at, origin, revision_id)
			 VALUES (?, ?, ?, ?, ?, 'orders', ?)`,
			task.ID, task.AttemptCount+1, nextHash, requestID, nowMs, revisionID,
		); err != nil {
			return FlowRevisionRecord{}, security.Conflict("Revisão já autorizada.")
		}
		if err := saveAttemptInput(ctx, tx, task.ID, task.AttemptCount+1, string(rawNext), nextHash, nowMs); err != nil {
			return FlowRevisionRecord{}, err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks SET state='queued',max_attempts=?,next_attempt_at=?,updated_at=?,last_error=NULL,revision=revision+1
 WHERE id=? AND revision=? AND state='failed'`, task.AttemptCount+1, nowMs, nowMs, task.ID, task.Revision)
		if err != nil {
			return FlowRevisionRecord{}, err
		}
		if count, _ := res.RowsAffected(); count != 1 {
			return FlowRevisionRecord{}, security.Conflict("O take mudou durante a aprovação.")
		}
		_ = AppendEventTx(ctx, tx, task.ID, "queued", nowMs, "", "revision_approved", "")
	} else if task.State == "completed" {
		if err := s.assertCompletedRevisionWindow(ctx, tx, task.ClientID); err != nil {
			return FlowRevisionRecord{}, err
		}
		if task.Input.Flow == nil {
			return FlowRevisionRecord{}, security.BadRequest("Configuração do Flow ausente no take.")
		}

		// Find original generator taskKey if this task itself reused an image.
		sourceKey := task.TaskKey
		if task.Input.Flow.ImageSourceTaskKey != "" {
			sourceKey = task.Input.Flow.ImageSourceTaskKey
		}
		replacementID = uuid.NewString()
		repKey, err := batches.StableImportID([]string{"flow-take-revision-v1", task.ID, revisionID})
		if err != nil {
			return FlowRevisionRecord{}, err
		}
		repInput := task.Input
		repInput.TaskKey = repKey
		repInput.Original = rec.Content.OriginalPrompts
		repInput.MaxAttempts = 1
		flowCopy := *task.Input.Flow
		flowCopy.ImageSourceTaskKey = sourceKey
		flowCopy.Approval.ImageGenerations = 0
		flowCopy.Approval.VideoGenerations = 1
		flowCopy.Approval.ApprovedAt = nowMs
		if flowCopy.Output != nil {
			outCopy := *flowCopy.Output
			outCopy.Filename = nextRevisionFilename(outCopy.Filename, replacementID[:6])
			flowCopy.Output = &outCopy
		}
		repInput.Flow = &flowCopy

		rawRep, err := batches.MarshalCompact(repInput)
		if err != nil {
			return FlowRevisionRecord{}, err
		}
		repHash, err := HashJSON(repInput)
		if err != nil {
			return FlowRevisionRecord{}, err
		}
		var batchArg any
		if task.BatchID != "" {
			batchArg = task.BatchID
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO queue_tasks
			 (id, client_id, task_key, batch_id, input, input_hash, state, attempt_count, max_attempts, revision, created_at, updated_at, next_attempt_at, safe_to_retry)
			 VALUES (?, ?, ?, ?, ?, ?, 'queued', 0, 1, 0, ?, ?, ?, 0)`,
			replacementID, task.ClientID, repKey, batchArg, string(rawRep), repHash, nowMs, nowMs, nowMs,
		); err != nil {
			return FlowRevisionRecord{}, err
		}
		evidRaw, _ := batches.MarshalCompact(struct {
			RevisionID  string `json:"revisionId"`
			ContentHash string `json:"contentHash"`
		}{RevisionID: revisionID, ContentHash: rec.ContentHash})
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO queue_task_substitutions
			 (original_task_id, replacement_task_id, request_id, authorized_at, original_input_hash, replacement_input_hash, evidence)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			task.ID, replacementID, requestID, nowMs, task.InputHash, repHash, string(evidRaw),
		); err != nil {
			return FlowRevisionRecord{}, security.Conflict("Este take já possui uma substituição revisada vinculada.")
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO queue_flow_retry_authorizations (task_id, attempt_number, input_hash, request_id, approved_at, origin, revision_id)
			 VALUES (?, 2, ?, ?, ?, 'orders', ?)`,
			replacementID, repHash, requestID, nowMs, revisionID,
		); err != nil {
			return FlowRevisionRecord{}, err
		}
		_ = AppendEventTx(ctx, tx, replacementID, "queued", nowMs, "", "completed_revision_created", "")
	} else {
		return FlowRevisionRecord{}, security.Conflict("Take inválido para aprovação de revisão.")
	}

	if startQueue {
		var opPaused int
		_ = tx.QueryRowContext(ctx, `SELECT operator_paused FROM queue_controls WHERE client_id=?`, task.ClientID).Scan(&opPaused)
		if opPaused == 0 {
			_, _ = tx.ExecContext(ctx, `UPDATE queue_controls SET running=1 WHERE client_id=?`, task.ClientID)
		}
	}
	if err := tx.Commit(); err != nil {
		return FlowRevisionRecord{}, err
	}
	out, err := s.Get(ctx, revisionID)
	if err == nil && replacementID != "" {
		out.ReplacementID = &replacementID
	}
	return out, err
}

// Get reads a revision record by UUID along with optional approval/replacement links.
func (s *FlowRevisionStore) Get(ctx context.Context, revisionID string) (FlowRevisionRecord, error) {
	var rec FlowRevisionRecord
	var contentRaw, srcRaw string
	err := s.q.DB().QueryRowContext(ctx,
		`SELECT id, task_id, base_attempt_id, task_revision, input_hash, content, content_hash, source_image, created_at
		 FROM queue_flow_revisions WHERE id=?`,
		revisionID,
	).Scan(&rec.ID, &rec.TaskID, &rec.BaseAttemptID, &rec.TaskRevision, &rec.InputHash, &contentRaw, &rec.ContentHash, &srcRaw, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FlowRevisionRecord{}, security.NotFound("Revisão de take não encontrada.")
	}
	if err != nil {
		return FlowRevisionRecord{}, err
	}
	if err := json.Unmarshal([]byte(contentRaw), &rec.Content); err != nil {
		return FlowRevisionRecord{}, err
	}
	if err := json.Unmarshal([]byte(srcRaw), &rec.SourceImage); err != nil {
		return FlowRevisionRecord{}, err
	}

	var approvedAt sql.NullInt64
	_ = s.q.DB().QueryRowContext(ctx, `SELECT approved_at FROM queue_flow_retry_authorizations WHERE revision_id=?`, revisionID).Scan(&approvedAt)
	if approvedAt.Valid {
		v := approvedAt.Int64
		rec.ApprovedAt = &v
	}
	var repTaskID sql.NullString
	_ = s.q.DB().QueryRowContext(ctx, `SELECT replacement_task_id FROM queue_task_substitutions WHERE original_task_id=?`, rec.TaskID).Scan(&repTaskID)
	if repTaskID.Valid {
		v := repTaskID.String
		rec.ReplacementID = &v
	}
	return rec, nil
}

func (s *FlowRevisionStore) assertCompletedRevisionWindow(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, clientID string) error {
	var r int
	err := q.QueryRowContext(ctx, `SELECT running FROM queue_controls WHERE client_id=?`, clientID).Scan(&r)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if r == 1 {
		return security.Conflict("Pause a fila antes de revisar um take concluído.")
	}
	var blockingCount int
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM queue_tasks WHERE client_id=? AND state IN ('dispatching','submitted','generating','download_pending','uncertain')`,
		clientID,
	).Scan(&blockingCount); err != nil {
		return err
	}
	if blockingCount > 0 {
		return security.Conflict("Revisão de take concluído exige ausência de takes ativos ou incertos.")
	}
	return nil
}

func (s *FlowRevisionStore) resolveConfirmedImage(ctx context.Context, task TaskRecord) (SourceImage, error) {
	if task.Input.Flow != nil && task.Input.Flow.ImageSourceTaskKey != "" {
		src, err := ResolveDispatchSourceImage(ctx, s.q, task, 2)
		if err == nil && src != nil {
			return *src, nil
		}
		if err != nil {
			return SourceImage{}, err
		}
	}
	mediaID, err := FindGeneratedImageMediaID(ctx, s.q.DB(), task.ID)
	if err != nil {
		return SourceImage{}, err
	}
	if mediaID == "" {
		return SourceImage{}, security.Conflict("Imagem confirmada não encontrada para revisão; gere apenas com nova tentativa.")
	}
	return SourceImage{TaskID: task.ID, MediaID: mediaID}, nil
}

func nextRevisionFilename(base, suffix string) string {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if ext == "" {
		ext = ".mp4"
	}
	return fmt.Sprintf("%s--revisao-%s%s", stem, suffix, ext)
}
