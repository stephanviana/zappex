package orders

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"

	"errors"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

// DispatchReview summarizes a dispatch group's recovery and closure eligibility.
type DispatchReview struct {
	OrderID         string                   `json:"orderId"`
	DispatchID      string                   `json:"dispatchId"`
	ClientID        string                   `json:"clientId"`
	State           string                   `json:"state"`
	Message         string                   `json:"message"`
	PreparationHash string                   `json:"preparationHash"`
	ReviewHash      string                   `json:"reviewHash"`
	MaxImages       int                      `json:"maxImages"`
	MaxVideos       int                      `json:"maxVideos"`
	TaskCount       int                      `json:"taskCount"`
	ActiveOrUncert  int                      `json:"activeOrUncertainCount"`
	Resumable       bool                     `json:"resumable"`
	Closable        bool                     `json:"closable"`
	Failure         *batches.DispatchFailure `json:"failure,omitempty"`
	Closure         *batches.ClosureRecord   `json:"closure,omitempty"`
}

// Approve validates an authorized client and dispatches a prepared order as grouped commands.
func Approve(
	ctx context.Context,
	dbPath string,
	libStore *library.Store,
	clients *security.ClientStore,
	idOrNumber, clientID string,
	nowMs int64,
) (Summary, error) {
	if _, err := uuid.Parse(clientID); err != nil {
		return Summary{}, security.BadRequest("clientId inválido.")
	}
	if _, err := clients.Authorized(ctx, clientID, security.BrowserExecutorID); err != nil {
		return Summary{}, err
	}

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		return Summary{}, err
	}
	defer database.Close()

	order, err := Get(ctx, dbPath, idOrNumber)
	if err != nil {
		return Summary{}, err
	}
	if order.ArchivedAt != nil {
		return Summary{}, security.Conflict("Pedido arquivado não aceita despacho.")
	}
	if (order.State == "dispatched" || order.State == "completed") && len(order.Dispatches) > 0 {
		return order, nil
	}
	if order.State != "prepared" {
		return Summary{}, security.Conflict("O pedido precisa estar preparado antes do despacho.")
	}

	var prepRaw string
	if err := database.QueryRowContext(ctx, `SELECT COALESCE(preparation, '') FROM production_orders WHERE id=?`, order.ID).Scan(&prepRaw); err != nil {
		return Summary{}, err
	}
	if prepRaw == "" {
		return Summary{}, security.Conflict("Preparação do pedido ausente.")
	}
	commands, err := approvedCommands(order, prepRaw, libStore, clientID, nowMs)
	if err != nil {
		return Summary{}, err
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := dispatchTx(ctx, tx, order.ID, *order.PreparationHash, clientID, commands, nowMs); err != nil {
		return Summary{}, err
	}
	if err := tx.Commit(); err != nil {
		return Summary{}, err
	}
	return Get(ctx, dbPath, order.ID)
}

// ReviewDispatch inspects a dispatch group to determine safe resumption or closure.
func ReviewDispatch(ctx context.Context, dbPath string, clients *security.ClientStore, idOrNumber, dispatchID string) (DispatchReview, error) {
	database, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return DispatchReview{}, err
	}
	defer database.Close()

	order, err := Get(ctx, dbPath, idOrNumber)
	if err != nil {
		return DispatchReview{}, err
	}
	var batchID string
	err = database.QueryRowContext(ctx,
		`SELECT batch_id FROM order_dispatches WHERE order_id=? AND dispatch_id=?`,
		order.ID, dispatchID,
	).Scan(&batchID)
	if errors.Is(err, sql.ErrNoRows) {
		return DispatchReview{}, security.NotFound("Grupo de despacho não pertence ao pedido.")
	}
	if err != nil {
		return DispatchReview{}, err
	}

	dStore := batches.NewDispatchStore(database)
	rec, err := dStore.Find(ctx, dispatchID)
	if err != nil {
		return DispatchReview{}, err
	}

	var taskTotal, terminalTasks, activeOrUncertain int
	if err := database.QueryRowContext(ctx,
		`SELECT COUNT(*),
		        COALESCE(SUM(CASE WHEN state IN ('completed','cancelled','failed') THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN state NOT IN ('completed','cancelled','failed') THEN 1 ELSE 0 END), 0)
		 FROM queue_tasks WHERE batch_id=?`,
		batchID,
	).Scan(&taskTotal, &terminalTasks, &activeOrUncertain); err != nil {
		return DispatchReview{}, err
	}

	var batchStatus string
	var batchProjID, batchAttempt sql.NullString
	batchExists := true
	bErr := database.QueryRowContext(ctx,
		`SELECT status, project_id, creation_attempt_id FROM flow_batches WHERE id=?`,
		batchID,
	).Scan(&batchStatus, &batchProjID, &batchAttempt)
	if errors.Is(bErr, sql.ErrNoRows) {
		batchExists = false
	} else if bErr != nil {
		return DispatchReview{}, bErr
	}

	_, authErr := clients.Authorized(ctx, rec.ClientID, security.BrowserExecutorID)
	clientValid := authErr == nil

	resumable := rec.State == "blocked" &&
		rec.Closure == nil &&
		clientValid &&
		taskTotal == 0 &&
		rec.Failure != nil &&
		rec.Failure.Stage == "project-creation" &&
		!rec.Failure.Sent &&
		(!batchExists || (batchStatus == "draft" && !batchProjID.Valid && !batchAttempt.Valid))

	creatingInFlight := batchExists && batchStatus == "creating"
	closable := rec.Closure == nil && !creatingInFlight && activeOrUncertain == 0 && (rec.State == "blocked" ||
		(rec.State == "pending" && taskTotal == 0 && (!batchExists || batchStatus == "draft")) ||
		(rec.State == "queued" && taskTotal > 0 && terminalTasks == taskTotal))

	prepHash := ""
	if order.PreparationHash != nil {
		prepHash = *order.PreparationHash
	}

	revHashBytes, err := batches.MarshalCompact(struct {
		OrderID         string                   `json:"orderId"`
		DispatchID      string                   `json:"dispatchId"`
		State           string                   `json:"state"`
		BodyHash        string                   `json:"bodyHash"`
		PreparationHash string                   `json:"preparationHash"`
		TaskTotal       int                      `json:"taskTotal"`
		Failure         *batches.DispatchFailure `json:"failure,omitempty"`
		Closed          bool                     `json:"closed"`
	}{
		OrderID:         order.ID,
		DispatchID:      dispatchID,
		State:           rec.State,
		BodyHash:        rec.BodyHash,
		PreparationHash: prepHash,
		TaskTotal:       taskTotal,
		Failure:         rec.Failure,
		Closed:          rec.Closure != nil,
	})
	if err != nil {
		return DispatchReview{}, err
	}
	revSum := sha256.Sum256(revHashBytes)

	return DispatchReview{
		OrderID:         order.ID,
		DispatchID:      dispatchID,
		ClientID:        rec.ClientID,
		State:           rec.State,
		Message:         rec.Message,
		PreparationHash: prepHash,
		ReviewHash:      hex.EncodeToString(revSum[:]),
		MaxImages:       rec.Command.Authorization.ImageGenerations,
		MaxVideos:       rec.Command.Authorization.VideoGenerations,
		TaskCount:       taskTotal,
		ActiveOrUncert:  activeOrUncertain,
		Resumable:       resumable,
		Closable:        closable,
		Failure:         rec.Failure,
		Closure:         rec.Closure,
	}, nil
}

// ResumeDispatch reauthorizes a blocked dispatch whose failure occurred strictly pre-send.
func ResumeDispatch(
	ctx context.Context,
	dbPath string,
	clients *security.ClientStore,
	idOrNumber, dispatchID, reviewHash, preparationHash string,
	nowMs int64,
) (DispatchReview, error) {
	review, err := ReviewDispatch(ctx, dbPath, clients, idOrNumber, dispatchID)
	if err != nil {
		return DispatchReview{}, err
	}
	if review.PreparationHash == "" || review.PreparationHash != preparationHash || review.ReviewHash != reviewHash {
		return DispatchReview{}, security.Conflict("Os hashes da revisão não correspondem ao estado atual.")
	}
	if !review.Resumable {
		return DispatchReview{}, security.Conflict("Este grupo não atende aos critérios de retomada segura.")
	}

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		return DispatchReview{}, err
	}
	defer database.Close()

	dStore := batches.NewDispatchStore(database)
	stored, err := dStore.Find(ctx, dispatchID)
	if err != nil {
		return DispatchReview{}, err
	}

	nextCmd := stored.Command
	nextCmd.Authorization.ApprovedAt = nowMs
	nextCmd.Authorization.ExpiresAt = nowMs + AuthTTLMs
	nextBodyBytes, err := batches.MarshalCompact(nextCmd)
	if err != nil {
		return DispatchReview{}, err
	}
	sum := sha256.Sum256(nextBodyBytes)
	nextBodyHash := hex.EncodeToString(sum[:])

	var prevFailArg any
	if stored.Failure != nil {
		rawFail, _ := batches.MarshalCompact(stored.Failure)
		prevFailArg = string(rawFail)
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return DispatchReview{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO dispatch_recoveries (dispatch_id, review_hash, previous_body, previous_message, previous_failure, authorized_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		dispatchID, reviewHash, stored.Body, stored.Message, prevFailArg, nowMs,
	); err != nil {
		return DispatchReview{}, security.Conflict("Esta revisão de retomada já foi registrada.")
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE dispatch_commands SET body=?, body_hash=?, state='pending', message='Retomada autorizada pelo operador.', failure=NULL
		 WHERE id=? AND state='blocked'`,
		string(nextBodyBytes), nextBodyHash, dispatchID,
	); err != nil {
		return DispatchReview{}, err
	}
	if err := tx.Commit(); err != nil {
		return DispatchReview{}, err
	}
	return ReviewDispatch(ctx, dbPath, clients, review.OrderID, dispatchID)
}

// CloseDispatch permanently closes an eligible dispatch group while preserving confirmed outputs.
func CloseDispatch(
	ctx context.Context,
	dbPath string,
	clients *security.ClientStore,
	idOrNumber, dispatchID, reviewHash, preparationHash, note string,
	nowMs int64,
) (DispatchReview, error) {
	review, err := ReviewDispatch(ctx, dbPath, clients, idOrNumber, dispatchID)
	if err != nil {
		return DispatchReview{}, err
	}
	if review.PreparationHash != preparationHash || review.ReviewHash != reviewHash {
		return DispatchReview{}, security.Conflict("Os hashes de revisão não correspondem ao grupo atual.")
	}
	if !review.Closable {
		return DispatchReview{}, security.Conflict("Grupo não elegível para encerramento (há takes pendentes, ativos ou incertos).")
	}
	if note == "" {
		note = "Grupo encerrado por solicitação no chat."
	}

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		return DispatchReview{}, err
	}
	defer database.Close()

	if _, err := database.ExecContext(ctx,
		`INSERT INTO dispatch_closures (dispatch_id, review_hash, preparation_hash, note, closed_at)
		 VALUES (?, ?, ?, ?, ?)`,
		dispatchID, reviewHash, preparationHash, clampText(note, 500), nowMs,
	); err != nil {
		return DispatchReview{}, security.Conflict("Grupo já encerrado.")
	}
	return ReviewDispatch(ctx, dbPath, clients, review.OrderID, dispatchID)
}
