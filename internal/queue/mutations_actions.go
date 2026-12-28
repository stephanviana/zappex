package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"flashflow/internal/batches"
	"flashflow/internal/security"
	"github.com/google/uuid"
)

// Action performs cancel, resolve, or retry_flow on a task idempotently by (clientId, requestId).
func (m *QueueMutations) Action(
	ctx context.Context,
	clientID string,
	req QueueActionRequest,
	nowMs int64,
	origin string,
	expectedImageGensOpt *int,
) (TaskSummary, error) {
	if _, err := uuid.Parse(req.TaskID); err != nil {
		return TaskSummary{}, security.BadRequest("taskId inválido.")
	}
	if _, err := uuid.Parse(req.RequestID); err != nil {
		return TaskSummary{}, security.BadRequest("requestId inválido.")
	}
	bodyHash, err := HashJSON(req)
	if err != nil {
		return TaskSummary{}, err
	}

	tx, err := m.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return TaskSummary{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var prevHash, prevTaskID string
	err = tx.QueryRowContext(ctx,
		`SELECT body_hash, task_id FROM queue_actions WHERE client_id=? AND request_id=?`,
		clientID, req.RequestID,
	).Scan(&prevHash, &prevTaskID)
	if err == nil {
		if prevHash != bodyHash {
			return TaskSummary{}, security.Conflict("requestId já utilizado com ação divergente.")
		}
		_ = tx.Commit()
		return NewQueueRepository(m.q).SummaryByID(ctx, prevTaskID)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return TaskSummary{}, err
	}

	task, err := scanTask(tx.QueryRowContext(ctx,
		`SELECT sequence, id, client_id, task_key, COALESCE(batch_id, ''), input, input_hash, state,
		        attempt_count, max_attempts, revision, created_at, updated_at, next_attempt_at,
		        COALESCE(active_attempt_id, ''), COALESCE(connection_id, ''), COALESCE(deadline_at, 0),
		        COALESCE(generation_id, ''), COALESCE(result, ''), COALESCE(last_error, ''), safe_to_retry
		 FROM queue_current_tasks WHERE id=? AND client_id=?`,
		req.TaskID, clientID,
	))
	if err != nil {
		return TaskSummary{}, err
	}
	if task.Revision != req.ExpectedRevision {
		return TaskSummary{}, security.Conflict("A revisão do take mudou. Atualize o diagnóstico antes de agir.")
	}
	if err := batches.AssertBatchDispatchOpen(ctx, tx, task.BatchID); err != nil {
		return TaskSummary{}, err
	}

	switch req.Action {
	case "cancel":
		if task.State != "queued" {
			return TaskSummary{}, security.Conflict("Somente takes na fila ('queued') podem ser cancelados.")
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks SET state='cancelled', updated_at=?, revision=revision+1 WHERE id=?`,
			nowMs, task.ID,
		); err != nil {
			return TaskSummary{}, err
		}
		if err := AppendEventTx(ctx, tx, task.ID, "cancelled", nowMs, "", "operator_cancel", ""); err != nil {
			return TaskSummary{}, err
		}
	case "resolve":
		if task.State != "uncertain" {
			return TaskSummary{}, security.Conflict("Somente takes em estado incerto podem ser resolvidos.")
		}
		if req.Outcome != "failed" && req.Outcome != "not_submitted" {
			return TaskSummary{}, security.BadRequest("Desfecho inválido para resolução.")
		}
		if err := resolveUncertain(ctx, tx, task, req.Outcome, nowMs); err != nil {
			return TaskSummary{}, err
		}
		safe := 0
		if req.Outcome == "not_submitted" {
			safe = 1
		}
		resolvedErr := QueueError{
			Code:         "operator_resolved_" + req.Outcome,
			Message:      req.Note,
			Retryable:    safe == 1,
			NotSubmitted: safe == 1,
		}
		errRaw, _ := batches.MarshalCompact(resolvedErr)
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks SET state='failed', safe_to_retry=?, last_error=?, updated_at=?, revision=revision+1 WHERE id=?`,
			safe, string(errRaw), nowMs, task.ID,
		); err != nil {
			return TaskSummary{}, err
		}
		if err := AppendEventTx(ctx, tx, task.ID, "failed", nowMs, "", "operator_resolved_"+req.Outcome, req.Note); err != nil {
			return TaskSummary{}, err
		}
	case "retry_flow":
		if task.State != "failed" || !req.ConfirmedFailure || !req.Approve {
			return TaskSummary{}, security.Conflict("Nova tentativa exige falha confirmada e autorização explícita.")
		}
		hasVideo, err := HasVideoLocationCheckpoint(ctx, tx, task.ID)
		if err != nil {
			return TaskSummary{}, err
		}
		if hasVideo {
			return TaskSummary{}, security.Conflict("Vídeo já localizado no Flow impede nova geração de mídia.")
		}
		hasOwnGenImg, err := FindGeneratedImageMediaID(ctx, tx, task.ID)
		if err != nil {
			return TaskSummary{}, err
		}
		expectedImgs := 1
		if task.Input.Flow != nil && (task.Input.Flow.ImageSourceTaskKey != "" || hasOwnGenImg != "") {
			expectedImgs = 0
		}
		if expectedImageGensOpt != nil && *expectedImageGensOpt != expectedImgs {
			return TaskSummary{}, security.Conflict(fmt.Sprintf("Contagem de imagens esperada é %d.", expectedImgs))
		}
		if task.Input.Flow == nil {
			return TaskSummary{}, security.BadRequest("Metadados do Flow ausentes.")
		}
		nextInput := task.Input
		nextInput.MaxAttempts = task.AttemptCount + 1
		nextInput.Flow.Approval.ImageGenerations = expectedImgs
		nextInput.Flow.Approval.ApprovedAt = nowMs
		rawNext, err := batches.MarshalCompact(nextInput)
		if err != nil {
			return TaskSummary{}, err
		}
		nextHash, err := HashJSON(nextInput)
		if err != nil {
			return TaskSummary{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO queue_flow_retry_authorizations (task_id, attempt_number, input_hash, request_id, approved_at, origin)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			task.ID, task.AttemptCount+1, nextHash, req.RequestID, nowMs, origin,
		); err != nil {
			return TaskSummary{}, security.Conflict("Autorização de repetição já registrada para esta tentativa.")
		}
		if err := saveAttemptInput(ctx, tx, task.ID, task.AttemptCount+1, string(rawNext), nextHash, nowMs); err != nil {
			return TaskSummary{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks
			 SET state='queued', max_attempts=?, next_attempt_at=?, updated_at=?, last_error=NULL, revision=revision+1
			 WHERE id=?`,
			task.AttemptCount+1, nowMs, nowMs, task.ID,
		); err != nil {
			return TaskSummary{}, err
		}
		if err := AppendEventTx(ctx, tx, task.ID, "queued", nowMs, "", "manual_retry", ""); err != nil {
			return TaskSummary{}, err
		}
		if req.StartQueue {
			var opPaused int
			_ = tx.QueryRowContext(ctx, `SELECT operator_paused FROM queue_controls WHERE client_id=?`, clientID).Scan(&opPaused)
			if opPaused == 0 {
				_, _ = tx.ExecContext(ctx, `UPDATE queue_controls SET running=1 WHERE client_id=?`, clientID)
			}
		}
	default:
		return TaskSummary{}, security.BadRequest("Ação de take desconhecida.")
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO queue_actions (client_id, request_id, body_hash, task_id) VALUES (?, ?, ?, ?)`,
		clientID, req.RequestID, bodyHash, task.ID,
	); err != nil {
		return TaskSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return TaskSummary{}, err
	}
	return NewQueueRepository(m.q).SummaryByID(ctx, task.ID)
}

func tryApplyAutoRetryTx(ctx context.Context, tx *sql.Tx, taskID, clientID, batchID, errJSON string, nowMs int64) (retried bool) {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT automatic_retry"); err != nil {
		return false
	}
	defer func() {
		if !retried {
			_, _ = tx.ExecContext(ctx, "ROLLBACK TO automatic_retry")
		}
		_, _ = tx.ExecContext(ctx, "RELEASE automatic_retry")
	}()
	var orderID string
	if err := tx.QueryRowContext(ctx, `SELECT order_id FROM order_dispatches WHERE batch_id=?`, batchID).Scan(&orderID); err != nil {
		return false
	}
	var policyID string
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM order_auto_retry_authorizations
		 WHERE order_id=? AND revoked_at IS NULL AND expires_at>?
		 ORDER BY authorized_at DESC LIMIT 1`,
		orderID, nowMs,
	).Scan(&policyID); err != nil {
		return false
	}
	var priorPolicyCount int
	_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM queue_flow_retry_authorizations WHERE task_id=? AND policy_id IS NOT NULL`, taskID).Scan(&priorPolicyCount)
	if priorPolicyCount > 0 {
		return false
	}
	hasVid, _ := HasVideoLocationCheckpoint(ctx, tx, taskID)
	if hasVid {
		return false
	}
	task, err := scanTask(tx.QueryRowContext(ctx,
		`SELECT sequence, id, client_id, task_key, COALESCE(batch_id, ''), input, input_hash, state,
		        attempt_count, max_attempts, revision, created_at, updated_at, next_attempt_at,
		        COALESCE(active_attempt_id, ''), COALESCE(connection_id, ''), COALESCE(deadline_at, 0),
		        COALESCE(generation_id, ''), COALESCE(result, ''), COALESCE(last_error, ''), safe_to_retry
		 FROM queue_current_tasks WHERE id=?`, taskID,
	))
	if err != nil || task.AttemptCount != 1 || task.Input.Flow == nil {
		return false
	}
	hasImg, _ := FindGeneratedImageMediaID(ctx, tx, taskID)
	if hasImg != "" || task.Input.Flow.ImageSourceTaskKey != "" {
		task.Input.Flow.Approval.ImageGenerations = 0
	}
	task.Input.MaxAttempts = 2
	rawInput, err := batches.MarshalCompact(task.Input)
	if err != nil {
		return false
	}
	nextHash, err := HashJSON(task.Input)
	if err != nil {
		return false
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO queue_flow_retry_authorizations (task_id, attempt_number, input_hash, request_id, approved_at, origin, policy_id)
		 VALUES (?, 2, ?, ?, ?, 'orders', ?)`,
		taskID, nextHash, uuid.NewString(), nowMs, policyID,
	); err != nil {
		return false
	}
	if err := saveAttemptInput(ctx, tx, task.ID, 2, string(rawInput), nextHash, nowMs); err != nil {
		return false
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE queue_tasks
		 SET state='queued', max_attempts=2, next_attempt_at=?, updated_at=?,
		     active_attempt_id=NULL, connection_id=NULL, deadline_at=NULL, last_error=?, safe_to_retry=1, revision=revision+1
		 WHERE id=?`,
		nowMs, nowMs, errJSON, taskID,
	); err != nil {
		return false
	}
	_ = AppendEventTx(ctx, tx, taskID, "queued", nowMs, "", "auto_retry_pre_send", "")
	_ = clientID
	return true
}
