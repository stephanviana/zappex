package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"flow-batch-automator/desktop/internal/security"
)

// FindGeneratedImageMediaID finds the confirmed image_generated checkpoint mediaId for taskID.
// Note: image_reused checkpoints are intentionally excluded so reuse chains cannot happen.
func FindGeneratedImageMediaID(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, taskID string) (string, error) {
	var payload string
	err := q.QueryRowContext(ctx,
		`SELECT payload FROM queue_checkpoints
		 WHERE task_id=? AND stage='image_generated'
		 ORDER BY sequence DESC LIMIT 1`,
		taskID,
	).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var parsed struct {
		MediaID string `json:"mediaId"`
	}
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		return "", err
	}
	return parsed.MediaID, nil
}

// FindLatestImageMediaID resolves either image_generated or image_reused mediaId for recovery.
func FindLatestImageMediaID(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, taskID string) (string, error) {
	var payload string
	err := q.QueryRowContext(ctx,
		`SELECT payload FROM queue_checkpoints
		 WHERE task_id=? AND stage IN ('image_generated', 'image_reused')
		 ORDER BY sequence DESC LIMIT 1`,
		taskID,
	).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var parsed struct {
		MediaID string `json:"mediaId"`
	}
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		return "", err
	}
	return parsed.MediaID, nil
}

// HasVideoLocationCheckpoint checks if the Flow video already exists on Google Flow servers
// (video_ready or download_started), which strictly forbids re-generating a video.
func HasVideoLocationCheckpoint(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, taskID string) (bool, error) {
	var exists int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM queue_checkpoints WHERE task_id=? AND stage IN ('video_ready', 'download_started')`,
		taskID,
	).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists > 0, nil
}

// ValidateBatchImageLinks validates incoming tasks to forbid chained reuse or cross-batch/ref mismatches.
func ValidateBatchImageLinks(ctx context.Context, q *QueueDatabase, clientID string, incoming []TaskInput) error {
	byKey := make(map[string]TaskInput, len(incoming))
	for _, t := range incoming {
		byKey[t.TaskKey] = t
	}
	for _, t := range incoming {
		if t.Flow == nil || t.Flow.ImageSourceTaskKey == "" {
			continue
		}
		if t.Flow.Approval.ImageGenerations != 0 {
			return security.BadRequest("Take com imageSourceTaskKey exige imageGenerations=0.")
		}
		if t.Flow.ImageSourceTaskKey == t.TaskKey {
			return security.BadRequest("Take não pode reutilizar imagem de si mesmo.")
		}
		src, inBatch := byKey[t.Flow.ImageSourceTaskKey]
		if !inBatch {
			rec, err := q.GetTaskByKey(ctx, clientID, t.Flow.ImageSourceTaskKey)
			if err != nil || rec.Input.Flow == nil {
				return security.BadRequest("Take gerador referenciado por imageSourceTaskKey não encontrado.")
			}
			src = rec.Input
		}
		if src.Flow == nil {
			return security.BadRequest("Take gerador inválido.")
		}
		if src.Flow.ImageSourceTaskKey != "" {
			return security.BadRequest("Não é permitido encadear reutilização de imagem.")
		}
		if src.Flow.BatchID != t.Flow.BatchID || src.Flow.ProjectID != t.Flow.ProjectID ||
			src.Flow.Reference.SHA256 != t.Flow.Reference.SHA256 {
			return security.BadRequest("Reutilização exige mesmo lote, projeto e material de referência.")
		}
	}
	return nil
}

// ResolveDispatchSourceImage resolves the exact confirmed image mediaId required before dispatching
// an attempt: either from imageSourceTaskKey (reuse) or from the task's own earlier image_generated.
func ResolveDispatchSourceImage(ctx context.Context, q *QueueDatabase, task TaskRecord, attemptNumber int) (*SourceImage, error) {
	if task.Input.Flow == nil {
		return nil, security.BadRequest("Configuração do Flow ausente no take.")
	}
	if task.Input.Flow.ImageSourceTaskKey != "" {
		src, err := q.GetTaskByKey(ctx, task.ClientID, task.Input.Flow.ImageSourceTaskKey)
		if err != nil {
			return nil, security.Conflict("Take gerador de imagem não encontrado.")
		}
		if src.ID == task.ID || src.BatchID != task.BatchID || src.Input.Flow == nil ||
			src.Input.Flow.ProjectID != task.Input.Flow.ProjectID ||
			src.Input.Flow.Reference.SHA256 != task.Input.Flow.Reference.SHA256 {
			return nil, security.Conflict("Contrato de reutilização inválido (dono/lote/projeto/material).")
		}
		mediaID, err := FindGeneratedImageMediaID(ctx, q.DB(), src.ID)
		if err != nil {
			return nil, err
		}
		if mediaID == "" {
			return nil, security.Conflict("Imagem do take gerador ainda não confirmada; sem fallback.")
		}
		return &SourceImage{TaskID: src.ID, MediaID: mediaID}, nil
	}

	if task.Input.Flow.Approval.ImageGenerations == 0 {
		if attemptNumber <= 1 {
			return nil, security.Conflict("Tentativa inicial com imageGenerations=0 exige imageSourceTaskKey.")
		}
		mediaID, err := FindGeneratedImageMediaID(ctx, q.DB(), task.ID)
		if err != nil {
			return nil, err
		}
		if mediaID == "" {
			return nil, security.Conflict("Imagem anterior confirmada não encontrada para reutilização.")
		}
		return &SourceImage{TaskID: task.ID, MediaID: mediaID}, nil
	}
	return nil, nil
}
