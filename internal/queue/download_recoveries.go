package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"zappex/internal/batches"
	"zappex/internal/security"
)

// DownloadRecoveries manages explicit download recovery authorizations and progress.
type DownloadRecoveries struct {
	q *QueueDatabase
}

// NewDownloadRecoveries creates a DownloadRecoveries store.
func NewDownloadRecoveries(q *QueueDatabase) *DownloadRecoveries {
	return &DownloadRecoveries{q: q}
}

// Authorize creates a download recovery command for an 'uncertain' task with a submitted video.
func (d *DownloadRecoveries) Authorize(ctx context.Context, taskID string, req DownloadRecoveryApproval, nowMs int64) (DownloadRecoveryRecord, error) {
	if !req.UserAuthorized {
		return DownloadRecoveryRecord{}, security.Forbidden("Recuperação exige userAuthorized=true.")
	}
	if _, err := uuid.Parse(taskID); err != nil {
		return DownloadRecoveryRecord{}, security.BadRequest("taskId inválido.")
	}
	if _, err := uuid.Parse(req.RequestID); err != nil {
		return DownloadRecoveryRecord{}, security.BadRequest("requestId inválido.")
	}

	task, err := d.q.GetTask(ctx, taskID)
	if err != nil {
		return DownloadRecoveryRecord{}, err
	}
	if task.State != "uncertain" || task.Revision != req.ExpectedRevision {
		return DownloadRecoveryRecord{}, security.Conflict("Take deve estar em estado incerto na revisão informada.")
	}
	if err := batches.AssertBatchDispatchOpen(ctx, d.q.DB(), task.BatchID); err != nil {
		return DownloadRecoveryRecord{}, err
	}
	if task.Input.Flow == nil {
		return DownloadRecoveryRecord{}, security.BadRequest("Take sem metadados do Flow.")
	}

	review, err := d.q.reviewAttempt(ctx, task)
	if err != nil {
		return DownloadRecoveryRecord{}, err
	}
	if !review.CanRecover || review.RecoveryID != "" {
		return DownloadRecoveryRecord{}, security.Conflict("Recuperação exige recibos da imagem e do vídeo na tentativa atual e nenhuma recuperação ativa.")
	}
	recoveryID := uuid.NewString()
	cmd := DownloadRecoveryCommand{
		RecoveryID:   recoveryID,
		TaskID:       task.ID,
		AttemptID:    review.AttemptID,
		ProjectID:    task.Input.Flow.ProjectID,
		ImageMediaID: review.ImageID,
		OperationID:  review.OperationID,
		VideoMediaID: review.VideoID,
		Output:       task.Input.Flow.Output,
	}
	cmdRaw, err := batches.MarshalCompact(cmd)
	if err != nil {
		return DownloadRecoveryRecord{}, err
	}
	bodyHash, err := HashJSON(cmd)
	if err != nil {
		return DownloadRecoveryRecord{}, err
	}

	inserted, err := d.q.DB().ExecContext(ctx,
		`INSERT INTO queue_download_recoveries
		 (id, client_id, task_id, attempt_id, task_revision, command, body_hash, state, authorized_at, video_media_id)
		 SELECT ?, ?, ?, ?, ?, ?, ?, 'authorized', ?, ? WHERE EXISTS (
    SELECT 1 FROM queue_tasks WHERE id=? AND revision=? AND state='uncertain')`,
		recoveryID, task.ClientID, task.ID, review.AttemptID, task.Revision, string(cmdRaw), bodyHash, nowMs, nullableStr(review.VideoID), task.ID, task.Revision,
	)
	if err != nil {
		return DownloadRecoveryRecord{}, security.Conflict("Já existe uma recuperação ativa para este take.")
	}
	if n, _ := inserted.RowsAffected(); n != 1 {
		return DownloadRecoveryRecord{}, security.Conflict("A revisão do take mudou. Atualize o diagnóstico.")
	}
	return d.Status(ctx, recoveryID)
}

// Status fetches a download recovery record by UUID.
func (d *DownloadRecoveries) Status(ctx context.Context, recoveryID string) (DownloadRecoveryRecord, error) {
	if _, err := uuid.Parse(recoveryID); err != nil {
		return DownloadRecoveryRecord{}, security.BadRequest("recoveryId inválido.")
	}
	var rec DownloadRecoveryRecord
	var cmdRaw string
	var claimedAt, finishedAt sql.NullInt64
	var vidID, dlID, resRaw, errCode sql.NullString
	err := d.q.DB().QueryRowContext(ctx,
		`SELECT id, client_id, task_id, attempt_id, task_revision, command, state, authorized_at,
		        claimed_at, finished_at, video_media_id, download_id, result, error_code
		 FROM queue_download_recoveries WHERE id=?`,
		recoveryID,
	).Scan(&rec.ID, &rec.ClientID, &rec.TaskID, &rec.AttemptID, &rec.TaskRevision, &cmdRaw, &rec.State, &rec.AuthorizedAt,
		&claimedAt, &finishedAt, &vidID, &dlID, &resRaw, &errCode)
	if errors.Is(err, sql.ErrNoRows) {
		return DownloadRecoveryRecord{}, security.NotFound("Recuperação de download não encontrada.")
	}
	if err != nil {
		return DownloadRecoveryRecord{}, err
	}
	if err := json.Unmarshal([]byte(cmdRaw), &rec.Command); err != nil {
		return DownloadRecoveryRecord{}, err
	}
	if claimedAt.Valid {
		v := claimedAt.Int64
		rec.ClaimedAt = &v
	}
	if finishedAt.Valid {
		v := finishedAt.Int64
		rec.FinishedAt = &v
	}
	if vidID.Valid {
		rec.VideoMediaID = vidID.String
	}
	if dlID.Valid {
		rec.DownloadID = dlID.String
	}
	if errCode.Valid {
		rec.ErrorCode = errCode.String
	}
	if resRaw.Valid && resRaw.String != "" {
		var r QueueResult
		if json.Unmarshal([]byte(resRaw.String), &r) == nil {
			rec.Result = &r
		}
	}
	return rec, nil
}

// Action handles state updates submitted by flow-mcp on POST /api/queue/download-recovery.
func (d *DownloadRecoveries) Action(ctx context.Context, clientID string, act DownloadRecoveryAction, nowMs int64) (DownloadRecoveryRecord, error) {
	tx, err := d.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return DownloadRecoveryRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var ownerID, taskID, attemptID, state, rawCommand, videoID, downloadID string
	var expectedTaskRev int
	err = tx.QueryRowContext(ctx,
		`SELECT client_id, task_id, attempt_id, task_revision, state, command,
		COALESCE(video_media_id,''), COALESCE(download_id,'') FROM queue_download_recoveries WHERE id=?`,
		act.RecoveryID,
	).Scan(&ownerID, &taskID, &attemptID, &expectedTaskRev, &state, &rawCommand, &videoID, &downloadID)
	if errors.Is(err, sql.ErrNoRows) {
		return DownloadRecoveryRecord{}, security.NotFound("Recuperação de download não encontrada.")
	}
	if err != nil {
		return DownloadRecoveryRecord{}, err
	}
	if ownerID != clientID {
		return DownloadRecoveryRecord{}, security.Forbidden("Recuperação pertence a outro executor.")
	}

	switch act.Action {
	case "claim":
		var current int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM queue_tasks WHERE id=? AND revision=? AND state='uncertain'", taskID, expectedTaskRev).Scan(&current); err != nil {
			return DownloadRecoveryRecord{}, err
		}
		if state != "authorized" || current != 1 {
			return DownloadRecoveryRecord{}, security.Conflict("Recuperação já iniciada ou encerrada.")
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_download_recoveries SET state='claimed', claimed_at=? WHERE id=?`,
			nowMs, act.RecoveryID,
		); err != nil {
			return DownloadRecoveryRecord{}, err
		}
	case "video_ready":
		if state != "claimed" || act.MediaID == "" || (videoID != "" && act.MediaID != videoID) || downloadID != "" {
			return DownloadRecoveryRecord{}, security.Conflict("Estado inválido para registrar video_ready.")
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_download_recoveries SET video_media_id=? WHERE id=?`,
			act.MediaID, act.RecoveryID,
		); err != nil {
			return DownloadRecoveryRecord{}, err
		}
	case "download_started":
		if state != "claimed" || videoID == "" || downloadID != "" || uuid.Validate(act.DownloadID) != nil {
			return DownloadRecoveryRecord{}, security.Conflict("Estado inválido para download_started.")
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_download_recoveries SET download_id=? WHERE id=?`,
			act.DownloadID, act.RecoveryID,
		); err != nil {
			return DownloadRecoveryRecord{}, err
		}
	case "complete":
		var cmd DownloadRecoveryCommand
		if state != "claimed" || json.Unmarshal([]byte(rawCommand), &cmd) != nil ||
			!matchesDownload(act.Result, cmd.Output, cmd.ImageMediaID, cmd.OperationID, videoID, downloadID) {
			return DownloadRecoveryRecord{}, security.Conflict("O resultado não corresponde à recuperação autorizada.")
		}
		resRaw, err := batches.MarshalCompact(act.Result)
		if err != nil {
			return DownloadRecoveryRecord{}, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_download_recoveries SET state='completed', finished_at=?, result=? WHERE id=?`,
			nowMs, string(resRaw), act.RecoveryID,
		); err != nil {
			return DownloadRecoveryRecord{}, err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks
			 SET state='completed', updated_at=?, result=?, revision=revision+1, last_error=NULL
			 WHERE id=? AND state='uncertain' AND revision=?`,
			nowMs, string(resRaw), taskID, expectedTaskRev,
		)
		if err != nil {
			return DownloadRecoveryRecord{}, err
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			return DownloadRecoveryRecord{}, security.Conflict("O take não está mais no estado incerto esperado.")
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_attempts SET state='completed', finished_at=? WHERE id=?`,
			nowMs, attemptID,
		); err != nil {
			return DownloadRecoveryRecord{}, err
		}
		if err := stopForReview(ctx, tx, clientID); err != nil {
			return DownloadRecoveryRecord{}, err
		}
		if err := AppendEventTx(ctx, tx, taskID, "completed", nowMs, attemptID, "download_recovered", ""); err != nil {
			return DownloadRecoveryRecord{}, err
		}
		if err := scheduleAfterDownload(ctx, tx, nowMs); err != nil {
			return DownloadRecoveryRecord{}, err
		}
	case "fail":
		if state != "claimed" {
			return DownloadRecoveryRecord{}, security.Conflict("Estado inválido para fail.")
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_download_recoveries SET state='failed', finished_at=?, error_code=? WHERE id=?`,
			nowMs, nullableStr(act.Code), act.RecoveryID,
		); err != nil {
			return DownloadRecoveryRecord{}, err
		}
	default:
		return DownloadRecoveryRecord{}, security.BadRequest("Ação de recuperação inválida.")
	}

	if err := tx.Commit(); err != nil {
		return DownloadRecoveryRecord{}, err
	}
	return d.Status(ctx, act.RecoveryID)
}

func nullableStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
