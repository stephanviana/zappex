package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// TaskDetail aggregates a task summary with its checkpoints, attempts, and events.
type TaskDetail struct {
	OriginalInput     TaskInput        `json:"originalInput"`
	OriginalInputHash string           `json:"originalInputHash"`
	Task              TaskSummary      `json:"task"`
	Checkpoints       []TaskCheckpoint `json:"checkpoints"`
	Attempts          []TaskAttempt    `json:"attempts"`
	Events            []TaskEvent      `json:"events"`
}

// QueueRepository serves read-only queue snapshots and take inspection details.
type QueueRepository struct {
	q *QueueDatabase
}

// NewQueueRepository constructs a QueueRepository.
func NewQueueRepository(q *QueueDatabase) *QueueRepository {
	return &QueueRepository{q: q}
}

// Snapshot builds the QueueSnapshot required by GET /api/queue and /manage/executor.
func (r *QueueRepository) Snapshot(ctx context.Context, clientID string) (QueueSnapshot, error) {
	running, paused, err := r.q.ControlState(ctx, clientID)
	if err != nil {
		return QueueSnapshot{}, err
	}
	rows, err := r.q.DB().QueryContext(ctx,
		`SELECT q.sequence, q.id, q.client_id, q.task_key, COALESCE(q.batch_id, ''), q.input, q.input_hash, q.state,
		        q.attempt_count, q.max_attempts, q.revision, q.created_at, q.updated_at, q.next_attempt_at,
		        COALESCE(q.active_attempt_id, ''), COALESCE(q.connection_id, ''), COALESCE(q.deadline_at, 0),
		        COALESCE(q.generation_id, ''), COALESCE(q.result, ''), COALESCE(q.last_error, ''), q.safe_to_retry,
		        b.name
		 FROM queue_current_tasks q
		 LEFT JOIN flow_batches b ON b.id = q.batch_id
		 LEFT JOIN queue_visibility v ON v.task_id = q.id AND v.revision = q.revision
		 WHERE q.client_id=? AND v.task_id IS NULL
		 ORDER BY q.sequence ASC`,
		clientID,
	)
	if err != nil {
		return QueueSnapshot{}, err
	}
	defer rows.Close()

	type row struct {
		record TaskRecord
		batch  sql.NullString
	}
	records := []row{}
	for rows.Next() {
		rec, batchName, err := scanTaskWithBatchName(rows)
		if err != nil {
			return QueueSnapshot{}, err
		}
		records = append(records, row{rec, batchName})
	}
	if err := rows.Err(); err != nil {
		return QueueSnapshot{}, err
	}
	if err := rows.Close(); err != nil {
		return QueueSnapshot{}, err
	}
	counts := make(map[string]int, len(AllTaskStates))
	for _, state := range AllTaskStates {
		counts[state] = 0
	}
	tasks := []TaskSummary{}
	blockedByReview := false
	for _, record := range records {
		summary := r.toSummary(ctx, record.record, record.batch)
		counts[summary.State]++
		if summary.State == "uncertain" {
			blockedByReview = true
		}
		tasks = append(tasks, summary)
	}

	projects, err := pendingProjects(ctx, r.q.DB(), clientID)
	if err != nil {
		return QueueSnapshot{}, err
	}
	return QueueSnapshot{
		Running:         running,
		OperatorPaused:  paused,
		BlockedByReview: blockedByReview || len(projects) > 0,
		ProjectReviews:  projects,
		Tasks:           tasks,
		Counts:          counts,
	}, nil
}

// SummaryByID returns the TaskSummary for one queue task UUID.
func (r *QueueRepository) SummaryByID(ctx context.Context, taskID string) (TaskSummary, error) {
	rec, err := r.q.GetTask(ctx, taskID)
	if err != nil {
		return TaskSummary{}, err
	}
	var batchName sql.NullString
	if rec.BatchID != "" {
		_ = r.q.DB().QueryRowContext(ctx, `SELECT name FROM flow_batches WHERE id=?`, rec.BatchID).Scan(&batchName)
	}
	return r.toSummary(ctx, rec, batchName), nil
}

// SummariesByIDs preserves slice order when loading newly enqueued tasks.
func (r *QueueRepository) SummariesByIDs(ctx context.Context, ids []string) ([]TaskSummary, error) {
	out := make([]TaskSummary, 0, len(ids))
	for _, id := range ids {
		s, err := r.SummaryByID(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// Detail fetches full task summary plus checkpoints, attempts, and events.
func (r *QueueRepository) Detail(ctx context.Context, taskID string) (TaskDetail, error) {
	summary, err := r.SummaryByID(ctx, taskID)
	if err != nil {
		return TaskDetail{}, err
	}
	cps, err := r.q.ListCheckpoints(ctx, taskID)
	if err != nil {
		return TaskDetail{}, err
	}
	atts, err := r.q.ListAttempts(ctx, taskID)
	if err != nil {
		return TaskDetail{}, err
	}
	evs, err := r.q.ListEvents(ctx, taskID)
	if err != nil {
		return TaskDetail{}, err
	}
	var raw, hash string
	if err := r.q.DB().QueryRowContext(ctx, "SELECT input,input_hash FROM queue_tasks WHERE id=?", taskID).Scan(&raw, &hash); err != nil {
		return TaskDetail{}, err
	}
	var original TaskInput
	if err := json.Unmarshal([]byte(raw), &original); err != nil {
		return TaskDetail{}, err
	}
	return TaskDetail{
		OriginalInput: original, OriginalInputHash: hash,
		Task:        summary,
		Checkpoints: cps,
		Attempts:    atts,
		Events:      evs,
	}, nil
}

func (r *QueueRepository) toSummary(ctx context.Context, rec TaskRecord, batchName sql.NullString) TaskSummary {
	var bIDPtr, bNamePtr, genPtr, stepPtr *string
	if rec.BatchID != "" {
		bID := rec.BatchID
		bIDPtr = &bID
	}
	if batchName.Valid && batchName.String != "" {
		bn := batchName.String
		bNamePtr = &bn
	}
	if rec.GenerationID != "" {
		g := rec.GenerationID
		genPtr = &g
	}
	var review *UncertainReview
	if rec.State == "uncertain" {
		review, _ = r.q.reviewAttempt(ctx, rec)
		if review != nil && review.step != "" {
			stepPtr = &review.step
		}
	} else if rec.ActiveAttemptID != "" || rec.State != "queued" {
		var latestStage string
		_ = r.q.DB().QueryRowContext(ctx,
			`SELECT stage FROM queue_checkpoints WHERE task_id=? ORDER BY sequence DESC LIMIT 1`,
			rec.ID,
		).Scan(&latestStage)
		if latestStage != "" {
			stepPtr = &latestStage
		}
	}

	return TaskSummary{
		Review:        review,
		BatchID:       bIDPtr,
		BatchName:     bNamePtr,
		ID:            rec.ID,
		TaskKey:       rec.TaskKey,
		Executor:      rec.Input.Executor,
		Step:          stepPtr,
		Product:       rec.Input.Product,
		Video:         rec.Input.Video,
		Format:        rec.Input.Format,
		Take:          rec.Input.Take,
		State:         rec.State,
		AttemptCount:  rec.AttemptCount,
		MaxAttempts:   rec.MaxAttempts,
		Revision:      rec.Revision,
		CreatedAt:     rec.CreatedAt,
		UpdatedAt:     rec.UpdatedAt,
		NextAttemptAt: rec.NextAttemptAt,
		GenerationID:  genPtr,
		SafeToRetry:   rec.SafeToRetry,
		Result:        rec.Result,
		LastError:     rec.LastError,
	}
}

func scanTaskWithBatchName(rows *sql.Rows) (TaskRecord, sql.NullString, error) {
	var t TaskRecord
	var safeInt int
	var batchName sql.NullString
	err := rows.Scan(
		&t.Sequence, &t.ID, &t.ClientID, &t.TaskKey, &t.BatchID, &t.InputRaw, &t.InputHash, &t.State,
		&t.AttemptCount, &t.MaxAttempts, &t.Revision, &t.CreatedAt, &t.UpdatedAt, &t.NextAttemptAt,
		&t.ActiveAttemptID, &t.ConnectionID, &t.DeadlineAt, &t.GenerationID, &t.ResultRaw, &t.LastErrorRaw, &safeInt,
		&batchName,
	)
	if err != nil {
		return TaskRecord{}, sql.NullString{}, err
	}
	t.SafeToRetry = safeInt == 1
	if err := unmarshalTaskFields(&t); err != nil {
		return TaskRecord{}, sql.NullString{}, err
	}
	return t, batchName, nil
}

func unmarshalTaskFields(t *TaskRecord) error {
	if err := stringsToInput(t.InputRaw, &t.Input); err != nil {
		return err
	}
	if t.ResultRaw != "" {
		var res QueueResult
		if err := stringsToJSON(t.ResultRaw, &res); err == nil {
			t.Result = &res
		}
	}
	if t.LastErrorRaw != "" {
		var qe QueueError
		if err := stringsToJSON(t.LastErrorRaw, &qe); err == nil {
			t.LastError = &qe
		}
	}
	return nil
}

func stringsToInput(raw string, out *TaskInput) error {
	return stringsToJSON(raw, out)
}

func stringsToJSON(raw string, out any) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return decodeJSON(raw, out)
}
