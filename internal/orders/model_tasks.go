package orders

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/google/uuid"
	"zappex/internal/batches"
	"zappex/internal/queue"
	"zappex/internal/security"
)

type modelTask struct {
	id, key, raw, hash, state string
	attempts                  int
	safe                      int
	errorCode                 string
}

func replaceModelTasks(ctx context.Context, tx *sql.Tx, batchID, request, model string, now int64) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT q.id,q.task_key,q.input,q.input_hash,q.state,q.attempt_count,q.safe_to_retry,
 COALESCE(json_extract(q.last_error,'$.code'),'') FROM queue_current_tasks q WHERE q.batch_id=?
 AND NOT EXISTS(SELECT 1 FROM queue_task_substitutions s WHERE s.original_task_id=q.id) ORDER BY q.sequence`, batchID)
	if err != nil {
		return 0, err
	}
	var tasks []modelTask
	for rows.Next() {
		var t modelTask
		if err := rows.Scan(&t.id, &t.key, &t.raw, &t.hash, &t.state, &t.attempts, &t.safe, &t.errorCode); err != nil {
			rows.Close()
			return 0, err
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	keys := map[string]string{}
	for _, t := range tasks {
		if t.state != "queued" && (t.state != "failed" || t.errorCode != "flow_model_unavailable" || t.safe != 1) {
			return 0, security.Conflict("Modelo só pode mudar antes do envio ou após falha confirmada de modelo indisponível.")
		}
		var checkpoints int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM queue_checkpoints WHERE task_id=?", t.id).Scan(&checkpoints); err != nil {
			return 0, err
		}
		if checkpoints > 0 {
			return 0, security.Conflict("Take com checkpoints não aceita substituição de modelo.")
		}
		// This persisted namespace keeps retries idempotent across the rename.
		key, err := batches.StableImportID([]string{"flashflow-model-v1", t.key, request})
		if err != nil {
			return 0, err
		}
		keys[t.key] = key
	}
	for _, t := range tasks {
		var input queue.TaskInput
		if json.Unmarshal([]byte(t.raw), &input) != nil || input.Flow == nil {
			return 0, security.Conflict("Entrada do take inválida.")
		}
		if source := input.Flow.ImageSourceTaskKey; source != "" {
			replacement, ok := keys[source]
			if !ok {
				return 0, security.Conflict("O gerador da imagem não faz parte da substituição.")
			}
			input.Flow.ImageSourceTaskKey = replacement
		}
		input.TaskKey = keys[t.key]
		input.Flow.ImageModel = model
		input.MaxAttempts = 1
		input.Flow.Approval.ApprovedAt = now
		raw, err := batches.MarshalCompact(input)
		if err != nil {
			return 0, err
		}
		hash, err := queue.HashJSON(input)
		if err != nil {
			return 0, err
		}
		id := uuid.NewString()
		_, err = tx.ExecContext(ctx, `INSERT INTO queue_tasks(client_id,id,task_key,batch_id,input,input_hash,state,attempt_count,max_attempts,revision,created_at,updated_at,next_attempt_at,safe_to_retry)
 SELECT client_id,?,?,?,?,?,'queued',0,1,0,?,?,?,0 FROM queue_tasks WHERE id=?`, id, input.TaskKey, batchID, string(raw), hash, now, now, now, t.id)
		if err != nil {
			return 0, err
		}
		evidence, _ := MarshalCompactJSON(map[string]string{"requestId": request, "imageModel": model})
		if _, err = tx.ExecContext(ctx, `INSERT INTO queue_task_substitutions(original_task_id,replacement_task_id,request_id,authorized_at,original_input_hash,replacement_input_hash,evidence)
 VALUES(?,?,?,?,?,?,?)`, t.id, id, request, now, t.hash, hash, evidence); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE queue_tasks SET state='cancelled',updated_at=?,revision=revision+1 WHERE id=?", now, t.id); err != nil {
			return 0, err
		}
		if err := queue.AppendEventTx(ctx, tx, id, "queued", now, "", "model_replacement", ""); err != nil {
			return 0, err
		}
	}
	return len(tasks), nil
}
