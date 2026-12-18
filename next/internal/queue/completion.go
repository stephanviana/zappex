package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"path"
	"strings"

	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

// Chrome verifies the MP4 bytes locally. The API must also bind its receipt
// to the authorized destination and to the exact operation, video and GUID.
func matchesDownload(result *QueueResult, output *FlowOutput, image, operation, video, guid string) bool {
	if result == nil || result.FileSize <= 0 || result.CompletedAt <= 0 ||
		image == "" || video == "" || operation == "" || uuid.Validate(guid) != nil ||
		result.ImageMediaID != image || result.OperationID != operation ||
		result.VideoMediaID != video || result.DownloadID != guid {
		return false
	}
	filename := strings.ReplaceAll(result.FilePath, "\\", "/")
	if !strings.HasSuffix(strings.ToLower(filename), ".mp4") || path.Clean(filename) != filename {
		return false
	}
	if output == nil {
		return true
	}
	expected := path.Join("Flow", strings.ReplaceAll(output.Directory, "\\", "/"), output.Filename)
	return strings.HasSuffix(filename, "/"+expected) && result.RelativePath == expected
}

func validateCompletion(ctx context.Context, tx *sql.Tx, msg QueueProgressMessage) error {
	var raw string
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(a.input,q.input) FROM queue_attempts a JOIN queue_current_tasks q ON q.id=a.task_id WHERE a.id=? AND q.id=?", msg.AttemptID, msg.TaskID).Scan(&raw); err != nil {
		return err
	}
	var input TaskInput
	if json.Unmarshal([]byte(raw), &input) != nil || input.Flow == nil {
		return security.Conflict("Entrada do take inválida.")
	}
	rows, err := tx.QueryContext(ctx, `SELECT stage,payload FROM queue_checkpoints WHERE task_id=? AND attempt_id=? ORDER BY sequence`, msg.TaskID, msg.AttemptID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var checkpoints []QueueCheckpointMessage
	for rows.Next() {
		var cp QueueCheckpointMessage
		var stage, payload string
		if err := rows.Scan(&stage, &payload); err != nil {
			return err
		}
		if json.Unmarshal([]byte(payload), &cp) != nil || cp.Stage != stage || cp.TaskID != msg.TaskID || cp.AttemptID != msg.AttemptID {
			return security.Conflict("Checkpoint incompatível com a tentativa.")
		}
		checkpoints = append(checkpoints, cp)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := matchCheckpoints(input.Flow, checkpoints, msg.Result); err != nil {
		return err
	}
	if input.Flow.Approval.ImageGenerations == 0 {
		return verifyReusedFrame(ctx, tx, msg.TaskID, input.Flow.ImageSourceTaskKey, checkpoints[0])
	}
	return nil
}

func verifyReusedFrame(ctx context.Context, tx *sql.Tx, taskID, sourceKey string, frame QueueCheckpointMessage) error {
	sourceID := taskID
	if sourceKey != "" {
		err := tx.QueryRowContext(ctx, `SELECT src.id FROM queue_tasks src JOIN queue_tasks dest
			ON dest.client_id=src.client_id AND dest.batch_id IS src.batch_id
			WHERE dest.id=? AND src.task_key=?`, taskID, sourceKey).Scan(&sourceID)
		if err != nil {
			return err
		}
	}
	imageID, err := FindGeneratedImageMediaID(ctx, tx, sourceID)
	if err != nil {
		return err
	}
	if frame.SourceTaskID != sourceID || frame.MediaID != imageID {
		return security.Conflict("Imagem reutilizada não corresponde ao take gerador.")
	}
	return nil
}

func matchCheckpoints(flow *FlowSettings, steps []QueueCheckpointMessage, result *QueueResult) error {
	mismatch := security.Conflict("O resultado não corresponde aos checkpoints e ao download autorizado.")
	if flow.Approval.ImageGenerations == 1 {
		if len(steps) != 5 || steps[0].Stage != "reference_uploaded" || steps[0].MediaID == "" || steps[1].Stage != "image_generated" {
			return mismatch
		}
		steps = steps[1:]
	} else if flow.Approval.ImageGenerations != 0 || len(steps) != 4 || steps[0].Stage != "image_reused" || steps[0].SourceTaskID == "" {
		return mismatch
	}
	guid, _ := steps[3].DownloadID.(string)
	if steps[1].Stage != "video_submitted" || steps[2].Stage != "video_ready" || steps[3].Stage != "download_started" ||
		!matchesDownload(result, flow.Output, steps[0].MediaID, steps[1].OperationID, steps[2].MediaID, guid) {
		return mismatch
	}
	return nil
}
