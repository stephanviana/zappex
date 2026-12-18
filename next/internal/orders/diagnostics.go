package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

// ConfirmedFile records a confirmed downloaded MP4 produced by an order task.
type ConfirmedFile struct {
	TaskID   string `json:"taskId"`
	Product  string `json:"product"`
	Video    string `json:"video"`
	Take     string `json:"take"`
	FilePath string `json:"filePath"`
	FileSize int64  `json:"fileSize"`
}

// OrderTaskDiagnostic enriches a queue task with attempts, checkpoints, and image reuse status.
type OrderTaskDiagnostic struct {
	Task            queue.TaskSummary      `json:"task"`
	ReplacementID   string                 `json:"replacementTaskId,omitempty"`
	HasConfirmedImg bool                   `json:"hasConfirmedImage"`
	ConfirmedImgID  string                 `json:"confirmedImageMediaId,omitempty"`
	HasVideoReady   bool                   `json:"hasVideoLocated"`
	Checkpoints     []queue.TaskCheckpoint `json:"checkpoints"`
	Attempts        []queue.TaskAttempt    `json:"attempts"`
}

// OrderDiagnosticReport aggregates real task state, files, dispatches, and auto-retry bounds.
type OrderDiagnosticReport struct {
	Order          Summary               `json:"order"`
	AutoRetry      AutoRetryStatus       `json:"autoRetry"`
	QueueRunning   bool                  `json:"queueRunning"`
	OperatorPaused bool                  `json:"operatorPaused"`
	Dispatches     []DispatchReview      `json:"dispatches"`
	Tasks          []OrderTaskDiagnostic `json:"tasks"`
	Files          []ConfirmedFile       `json:"files"`
}

// OrderMonitorSnapshot returns the read-only snapshot consumed by flow_wait_order.
type OrderMonitorSnapshot struct {
	ExpectedDownloads int             `json:"expectedDownloads"`
	OrderID           string          `json:"orderId"`
	Number            int             `json:"number"`
	OrderState        string          `json:"orderState"`
	Status            string          `json:"status"` // in_progress | completed | stopped | failed | uncertain
	Reason            string          `json:"reason,omitempty"`
	Connected         bool            `json:"connected"`
	QueueRunning      bool            `json:"queueRunning"`
	OperatorPaused    bool            `json:"operatorPaused"`
	PendingDispatch   int             `json:"pendingDispatches"`
	BlockedDispatch   int             `json:"blockedDispatches"`
	Counts            map[string]int  `json:"counts"`
	Files             []ConfirmedFile `json:"files"`
}

// TakeReviewSnapshot delivers full context, prompts, checkpoints, and library revision for flow_review_take.
type TakeReviewSnapshot struct {
	OrderID         string                  `json:"orderId"`
	Task            queue.TaskSummary       `json:"task"`
	Original        batches.OriginalPrompts `json:"original"`
	ConfirmedImgID  string                  `json:"confirmedImageMediaId,omitempty"`
	SourceTaskID    string                  `json:"sourceImageTaskId,omitempty"`
	Checkpoints     []queue.TaskCheckpoint  `json:"checkpoints"`
	Attempts        []queue.TaskAttempt     `json:"attempts"`
	Instructions    []InstructionFile       `json:"instructions,omitempty"`
	LibraryRevision string                  `json:"libraryRevision,omitempty"`
}

// ModelReplacementRequest authorizes replacing imageModel across an intact dispatched order.
type ModelReplacementRequest struct {
	PreparationHash string `json:"preparationHash"`
	RequestID       string `json:"requestId"`
	ImageModel      string `json:"imageModel"`
	UserAuthorized  bool   `json:"userAuthorized"`
}

// ModelReplacementResult summarizes updated tasks and dispatch versions.
type ModelReplacementResult struct {
	ID         string `json:"id"`
	OrderID    string `json:"orderId"`
	ImageModel string `json:"imageModel"`
	Updated    int    `json:"updatedTasks"`
}

// OrderDiagnostic builds a full diagnostic report for idOrNumber.
func OrderDiagnostic(
	ctx context.Context,
	dbPath string,
	clients *security.ClientStore,
	idOrNumber string,
	nowMs int64,
) (OrderDiagnosticReport, error) {
	database, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return OrderDiagnosticReport{}, err
	}
	defer database.Close()

	order, err := Get(ctx, dbPath, idOrNumber)
	if err != nil {
		return OrderDiagnosticReport{}, err
	}

	qDB := queue.NewQueueDatabase(database)
	qRepo := queue.NewQueueRepository(qDB)

	dispRows, err := database.QueryContext(ctx,
		`SELECT dispatch_id, batch_id FROM order_dispatches WHERE order_id=?`,
		order.ID,
	)
	if err != nil {
		return OrderDiagnosticReport{}, err
	}
	var dispatchIDs, batchIDs []string
	for dispRows.Next() {
		var did, bid string
		if err := dispRows.Scan(&did, &bid); err != nil {
			dispRows.Close()
			return OrderDiagnosticReport{}, err
		}
		dispatchIDs = append(dispatchIDs, did)
		batchIDs = append(batchIDs, bid)
	}
	dispRows.Close()

	dispatches := make([]DispatchReview, 0, len(dispatchIDs))
	var primaryClientID string
	for _, did := range dispatchIDs {
		rev, err := ReviewDispatch(ctx, dbPath, clients, order.ID, did)
		if err != nil {
			return OrderDiagnosticReport{}, err
		}
		if primaryClientID == "" {
			primaryClientID = rev.ClientID
		}
		dispatches = append(dispatches, rev)
	}

	var queueRunning, opPaused bool
	if primaryClientID != "" {
		queueRunning, opPaused, _ = qDB.ControlState(ctx, primaryClientID)
	}

	var taskDiags []OrderTaskDiagnostic
	var files []ConfirmedFile
	for _, bid := range batchIDs {
		tRows, err := database.QueryContext(ctx, `SELECT id FROM queue_tasks WHERE batch_id=? ORDER BY sequence ASC`, bid)
		if err != nil {
			return OrderDiagnosticReport{}, err
		}
		var taskIDs []string
		for tRows.Next() {
			var tid string
			if err := tRows.Scan(&tid); err != nil {
				tRows.Close()
				return OrderDiagnosticReport{}, err
			}
			taskIDs = append(taskIDs, tid)
		}
		tRows.Close()

		for _, tid := range taskIDs {
			detail, err := qRepo.Detail(ctx, tid)
			if err != nil {
				return OrderDiagnosticReport{}, err
			}
			imgID, _ := queue.FindGeneratedImageMediaID(ctx, database, tid)
			if imgID == "" {
				imgID, _ = queue.FindLatestImageMediaID(ctx, database, tid)
			}
			hasVid, _ := queue.HasVideoLocationCheckpoint(ctx, database, tid)
			var repID sql.NullString
			_ = database.QueryRowContext(ctx, `SELECT replacement_task_id FROM queue_task_substitutions WHERE original_task_id=?`, tid).Scan(&repID)

			taskDiags = append(taskDiags, OrderTaskDiagnostic{
				Task:            detail.Task,
				ReplacementID:   repID.String,
				HasConfirmedImg: imgID != "",
				ConfirmedImgID:  imgID,
				HasVideoReady:   hasVid,
				Checkpoints:     detail.Checkpoints,
				Attempts:        detail.Attempts,
			})
			if detail.Task.State == "completed" && detail.Task.Result != nil && detail.Task.Result.FilePath != "" {
				files = append(files, ConfirmedFile{
					TaskID:   detail.Task.ID,
					Product:  detail.Task.Product,
					Video:    detail.Task.Video,
					Take:     detail.Task.Take,
					FilePath: detail.Task.Result.FilePath,
					FileSize: detail.Task.Result.FileSize,
				})
			}
		}
	}

	autoRetry := readActiveAutoRetry(ctx, database, order.ID, nowMs)
	return OrderDiagnosticReport{
		Order:          order,
		AutoRetry:      autoRetry,
		QueueRunning:   queueRunning,
		OperatorPaused: opPaused,
		Dispatches:     dispatches,
		Tasks:          taskDiags,
		Files:          files,
	}, nil
}

// Monitor computes the read-only execution monitor snapshot used by flow_wait_order.
func Monitor(
	ctx context.Context,
	dbPath string,
	clients *security.ClientStore,
	isConnected func(clientID string) bool,
	idOrNumber string,
	nowMs int64,
) (OrderMonitorSnapshot, error) {
	diag, err := OrderDiagnostic(ctx, dbPath, clients, idOrNumber, nowMs)
	if err != nil {
		return OrderMonitorSnapshot{}, err
	}
	counts := make(map[string]int, len(queue.AllTaskStates))
	for _, st := range queue.AllTaskStates {
		counts[st] = 0
	}
	currentFiles := make([]ConfirmedFile, 0, len(diag.Files))
	replaced := make(map[string]bool)
	for _, t := range diag.Tasks {
		if t.ReplacementID != "" {
			replaced[t.Task.ID] = true
			continue
		}
		counts[t.Task.State]++
	}
	for _, file := range diag.Files {
		if !replaced[file.TaskID] {
			currentFiles = append(currentFiles, file)
		}
	}

	pendingDisp, blockedDisp := 0, 0
	connected := false
	expected := diag.Order.GenerationCounts.Videos
	for _, d := range diag.Dispatches {
		if isConnected != nil && isConnected(d.ClientID) {
			connected = true
		}
		if d.Closure != nil {
			continue
		}
		switch d.State {
		case "pending":
			pendingDisp++
		case "blocked":
			blockedDisp++
		}
	}

	activeCount := counts["dispatching"] + counts["submitted"] + counts["generating"] + counts["download_pending"]
	status := "stopped"
	reason := ""
	switch {
	case counts["uncertain"] > 0:
		status = "uncertain"
		reason = "take_uncertain"
	case blockedDisp > 0:
		status = "stopped"
		reason = "dispatch_blocked"
	case diag.OperatorPaused && activeCount == 0:
		status = "stopped"
		reason = "paused"
	case activeCount > 0 || (diag.QueueRunning && (counts["queued"] > 0 || pendingDisp > 0)):
		if !connected && activeCount == 0 {
			status = "stopped"
			reason = "executor_disconnected"
		} else {
			status = "in_progress"
		}
	case pendingDisp > 0 || counts["queued"] > 0:
		if !diag.QueueRunning {
			status = "stopped"
			reason = "queue_paused"
		} else if !connected {
			status = "stopped"
			reason = "executor_disconnected"
		} else {
			status = "in_progress"
		}
	case len(diag.Tasks) > 0 && counts["failed"] > 0 && counts["completed"] < len(diag.Tasks):
		status = "failed"
		reason = "take_failed"
	case expected > 0 && len(currentFiles) == expected && counts["completed"] == expected && counts["cancelled"] == 0:
		status = "completed"
	case counts["completed"] > 0:
		reason = "incomplete_downloads"
	case diag.Order.State == "dispatched" && pendingDisp == 0 && len(diag.Tasks) == 0:
		status = "stopped"
		reason = "dispatches_closed"
	}

	return OrderMonitorSnapshot{
		OrderID:           diag.Order.ID,
		Number:            diag.Order.Number,
		OrderState:        diag.Order.State,
		Status:            status,
		Reason:            reason,
		Connected:         connected,
		QueueRunning:      diag.QueueRunning,
		OperatorPaused:    diag.OperatorPaused,
		PendingDispatch:   pendingDisp,
		BlockedDispatch:   blockedDisp,
		Counts:            counts,
		Files:             currentFiles,
		ExpectedDownloads: expected,
	}, nil
}

// ReviewTake loads detailed take prompts, attempts, checkpoints, confirmed image, and captured instructions.
func ReviewTake(ctx context.Context, dbPath string, libStore *library.Store, taskID string) (TakeReviewSnapshot, error) {
	if _, err := uuid.Parse(taskID); err != nil {
		return TakeReviewSnapshot{}, security.BadRequest("taskId inválido.")
	}
	database, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return TakeReviewSnapshot{}, err
	}
	defer database.Close()

	qDB := queue.NewQueueDatabase(database)
	qRepo := queue.NewQueueRepository(qDB)
	taskRec, err := qDB.GetTask(ctx, taskID)
	if err != nil {
		return TakeReviewSnapshot{}, err
	}
	detail, err := qRepo.Detail(ctx, taskID)
	if err != nil {
		return TakeReviewSnapshot{}, err
	}

	var orderID, prepRaw string
	err = database.QueryRowContext(ctx,
		`SELECT o.id, COALESCE(o.preparation, '')
		 FROM order_dispatches d JOIN production_orders o ON o.id = d.order_id
		 WHERE d.batch_id=?`,
		taskRec.BatchID,
	).Scan(&orderID, &prepRaw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return TakeReviewSnapshot{}, err
	}

	imgID, _ := queue.FindGeneratedImageMediaID(ctx, database, taskID)
	srcTaskID := taskID
	if imgID == "" && taskRec.Input.Flow != nil && taskRec.Input.Flow.ImageSourceTaskKey != "" {
		if src, sErr := queue.ResolveDispatchSourceImage(ctx, qDB, taskRec, 2); sErr == nil && src != nil {
			imgID = src.MediaID
			srcTaskID = src.TaskID
		}
	}

	var instructions []InstructionFile
	var revID string
	if prepRaw != "" && libStore != nil {
		var pub OrderPublication
		if json.Unmarshal([]byte(prepRaw), &pub) == nil && pub.LibraryRevision != "" {
			revID = pub.LibraryRevision
			if rev, rErr := libStore.Revision(revID); rErr == nil {
				for p, txt := range rev.Files {
					instructions = append(instructions, InstructionFile{Path: p, Text: txt})
				}
			}
		}
	}

	return TakeReviewSnapshot{
		OrderID:         orderID,
		Task:            detail.Task,
		Original:        taskRec.Input.Original,
		ConfirmedImgID:  imgID,
		SourceTaskID:    srcTaskID,
		Checkpoints:     detail.Checkpoints,
		Attempts:        detail.Attempts,
		Instructions:    instructions,
		LibraryRevision: revID,
	}, nil
}

func readActiveAutoRetry(ctx context.Context, dbHandle *sql.DB, orderID string, nowMs int64) AutoRetryStatus {
	var id string
	var authAt, expAt int64
	err := dbHandle.QueryRowContext(ctx,
		`SELECT id, authorized_at, expires_at FROM order_auto_retry_authorizations
		 WHERE order_id=? AND revoked_at IS NULL AND expires_at>?
		 ORDER BY authorized_at DESC LIMIT 1`,
		orderID, nowMs,
	).Scan(&id, &authAt, &expAt)
	if err != nil {
		return AutoRetryStatus{Enabled: false}
	}
	return AutoRetryStatus{Enabled: true, PolicyID: id, AuthorizedAt: &authAt, ExpiresAt: &expAt}
}
