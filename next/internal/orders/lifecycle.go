package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

// Claim acquires or refreshes an active preparation lease for an order,
// automatically validating and capturing local library revisions when modified.
func Claim(ctx context.Context, dbPath string, libStore *library.Store, idOrNumber, worker string, revise bool, nowMs int64) (ClaimResult, error) {
	// Legacy orders initialize capture metadata only when explicitly prepared.
	initialized, err := library.NewStore(libStore.Root)
	if err != nil {
		return ClaimResult{}, err
	}
	libStore = initialized
	if strings.TrimSpace(worker) == "" {
		return ClaimResult{}, security.BadRequest("worker é obrigatório.")
	}
	status, err := libStore.Status()
	if err != nil {
		return ClaimResult{}, err
	}
	if !status.Configured || status.Problem != nil {
		msg := "Biblioteca criativa não configurada ou inválida."
		if status.Problem != nil {
			msg = *status.Problem
		}
		return ClaimResult{}, security.BadRequest(msg)
	}

	var revisionID string
	if status.Revision == nil || status.Changed {
		rev, err := libStore.Publish(status.DraftHash, fmt.Sprintf("Captura automática para %s", idOrNumber))
		if err != nil {
			return ClaimResult{}, security.BadRequest(err.Error())
		}
		revisionID = rev.Revision
	} else {
		revisionID = *status.Revision
	}

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		return ClaimResult{}, err
	}
	defer database.Close()

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return ClaimResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	orderRow, err := querySingleOrderTx(ctx, tx, idOrNumber)
	if err != nil {
		return ClaimResult{}, err
	}
	if orderRow.ArchivedAt != nil {
		return ClaimResult{}, security.Conflict("Pedido arquivado não pode ser reservado.")
	}
	allowed := orderRow.State == "awaiting-preparation" ||
		(orderRow.State == "preparing" && orderRow.Lease != nil && orderRow.Lease.ExpiresAt <= nowMs) ||
		(revise && orderRow.State == "prepared")
	if !allowed {
		return ClaimResult{}, security.Conflict("O pedido não pode ser reservado no estado atual: " + orderRow.State)
	}

	leaseID := uuid.NewString()
	expiresAt := nowMs + LeaseTTLMs
	if _, err := tx.ExecContext(ctx,
		`UPDATE production_orders
		 SET state='preparing', lease_id=?, lease_worker=?, lease_expires_at=?
		 WHERE id=?`,
		leaseID, worker, expiresAt, orderRow.ID,
	); err != nil {
		return ClaimResult{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO order_library_bindings (order_id, lease_id, revision) VALUES (?, ?, ?)`,
		orderRow.ID, leaseID, revisionID,
	); err != nil {
		return ClaimResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ClaimResult{}, err
	}
	updated, err := Get(ctx, dbPath, orderRow.ID)
	if err != nil {
		return ClaimResult{}, err
	}
	return ClaimResult{LeaseID: leaseID, Order: updated}, nil
}

// Heartbeat extends an active preparation lease for 30 more minutes.
func Heartbeat(ctx context.Context, dbPath, idOrNumber, leaseID string, nowMs int64) (Summary, error) {
	if _, err := uuid.Parse(leaseID); err != nil {
		return Summary{}, security.BadRequest("leaseId inválido.")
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
	expiresAt := nowMs + LeaseTTLMs
	res, err := database.ExecContext(ctx,
		`UPDATE production_orders
		 SET lease_expires_at=?
		 WHERE id=? AND state='preparing' AND lease_id=? AND lease_expires_at>?`,
		expiresAt, order.ID, leaseID, nowMs,
	)
	if err != nil {
		return Summary{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return Summary{}, err
	}
	if affected == 0 {
		return Summary{}, security.Conflict("Reserva expirada ou inválida.")
	}
	return Get(ctx, dbPath, order.ID)
}

// Context loads the captured library revision bound to the order's active lease.
func Context(ctx context.Context, dbPath string, libStore *library.Store, idOrNumber, leaseID string, nowMs int64) (LibraryContext, error) {
	if _, err := uuid.Parse(leaseID); err != nil {
		return LibraryContext{}, security.BadRequest("leaseId inválido.")
	}
	database, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return LibraryContext{}, err
	}
	defer database.Close()

	orderRow, err := querySingleOrderTx(ctx, database, idOrNumber)
	if err != nil {
		return LibraryContext{}, err
	}
	if orderRow.State != "preparing" || orderRow.Lease == nil || orderRow.Lease.ExpiresAt <= nowMs {
		return LibraryContext{}, security.Conflict("Reserva inativa ou expirada.")
	}

	var storedLease, revID string
	err = database.QueryRowContext(ctx,
		`SELECT p.lease_id, b.revision
		 FROM production_orders p
		 JOIN order_library_bindings b ON b.order_id = p.id AND b.lease_id = p.lease_id
		 WHERE p.id=?`,
		orderRow.ID,
	).Scan(&storedLease, &revID)
	if errors.Is(err, sql.ErrNoRows) || storedLease != leaseID {
		return LibraryContext{}, security.Forbidden("leaseId não corresponde à reserva ativa.")
	}
	if err != nil {
		return LibraryContext{}, err
	}

	rev, err := libStore.Revision(revID)
	if err != nil {
		return LibraryContext{}, err
	}
	resolved, err := library.ResolvedFiles(rev.Files)
	if err != nil {
		return LibraryContext{}, err
	}
	catalogue, err := library.Catalogue(resolved)
	if err != nil {
		return LibraryContext{}, err
	}

	keys := make([]string, 0, len(rev.Files))
	for k := range rev.Files {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	instructions := make([]InstructionFile, 0, len(keys))
	var combined strings.Builder
	for _, k := range keys {
		text := rev.Files[k]
		instructions = append(instructions, InstructionFile{Path: k, Text: text})
		fmt.Fprintf(&combined, "## %s\n\n%s\n\n", k, text)
	}
	return LibraryContext{
		Revision:     rev.Revision,
		Instructions: instructions,
		Rules:        strings.TrimSpace(combined.String()),
		Formats:      catalogue,
	}, nil
}

// Publish validates and persists an authored preparation, and optionally executes immediately.
func Publish(
	ctx context.Context,
	dbPath string,
	libStore *library.Store,
	clients *security.ClientStore,
	idOrNumber string,
	pub OrderPublication,
	nowMs int64,
) (Summary, error) {
	if _, err := uuid.Parse(pub.LeaseID); err != nil {
		return Summary{}, security.BadRequest("leaseId inválido.")
	}
	rev, err := libStore.Revision(pub.LibraryRevision)
	if err != nil {
		return Summary{}, security.BadRequest("Captura da biblioteca não encontrada.")
	}

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		return Summary{}, err
	}
	defer database.Close()

	orderSummary, err := Get(ctx, dbPath, idOrNumber)
	if err != nil {
		return Summary{}, err
	}
	clientID := uuid.NewString()
	if pub.Execution != nil {
		if !pub.Execution.UserAuthorized {
			return Summary{}, security.Forbidden("Execução exige userAuthorized=true.")
		}
		clientID = pub.Execution.ClientID
		if _, err := clients.Authorized(ctx, clientID, security.BrowserExecutorID); err != nil {
			return Summary{}, err
		}
	}
	commands, err := CompileDispatchChunks(orderSummary, pub, rev, clientID, nowMs)
	if err != nil {
		return Summary{}, err
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var state, activeLease, boundRev string
	var expiresAt int64
	err = tx.QueryRowContext(ctx,
		`SELECT p.state, COALESCE(p.lease_id, ''), COALESCE(p.lease_expires_at, 0), COALESCE(b.revision, '')
		 FROM production_orders p
		 LEFT JOIN order_library_bindings b ON b.order_id=p.id AND b.lease_id=p.lease_id
		 WHERE p.id=?`,
		orderSummary.ID,
	).Scan(&state, &activeLease, &expiresAt, &boundRev)
	if err != nil {
		return Summary{}, err
	}
	if state != "preparing" || activeLease != pub.LeaseID || expiresAt <= nowMs {
		return Summary{}, security.Conflict("Reserva inativa ou expirada.")
	}
	if boundRev != pub.LibraryRevision {
		return Summary{}, security.Conflict("libraryRevision diverge da captura vinculada à reserva.")
	}

	storedPub := freeze(pub, commands)
	rawPub, err := MarshalCompactJSON(storedPub)
	if err != nil {
		return Summary{}, err
	}
	prepHash, err := ContentHash(storedPub)
	if err != nil {
		return Summary{}, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO order_preparations (order_id, hash, body, created_at) VALUES (?, ?, ?, ?)`,
		orderSummary.ID, prepHash, rawPub, nowMs,
	); err != nil {
		return Summary{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE production_orders
		 SET state='prepared', preparation=?, preparation_hash=?, lease_id=NULL, lease_worker=NULL, lease_expires_at=NULL
		 WHERE id=?`,
		rawPub, prepHash, orderSummary.ID,
	); err != nil {
		return Summary{}, err
	}
	if pub.Execution != nil {
		if err := dispatchTx(ctx, tx, orderSummary.ID, prepHash, clientID, commands, nowMs); err != nil {
			return Summary{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Summary{}, err
	}
	return Get(ctx, dbPath, orderSummary.ID)
}

// SetAutoRetry enables (24h window) or revokes automatic pre-send retries for an order.
func SetAutoRetry(ctx context.Context, dbPath, idOrNumber string, enabled bool, nowMs int64) (AutoRetryStatus, error) {
	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		return AutoRetryStatus{}, err
	}
	defer database.Close()

	order, err := Get(ctx, dbPath, idOrNumber)
	if err != nil {
		return AutoRetryStatus{}, err
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return AutoRetryStatus{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`UPDATE order_auto_retry_authorizations SET revoked_at=? WHERE order_id=? AND revoked_at IS NULL`,
		nowMs, order.ID,
	); err != nil {
		return AutoRetryStatus{}, err
	}
	var out AutoRetryStatus
	if enabled {
		id := uuid.NewString()
		exp := nowMs + AuthTTLMs
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO order_auto_retry_authorizations (id, order_id, authorized_at, expires_at, revoked_at)
			 VALUES (?, ?, ?, ?, NULL)`,
			id, order.ID, nowMs, exp,
		); err != nil {
			return AutoRetryStatus{}, err
		}
		out = AutoRetryStatus{Enabled: true, PolicyID: id, AuthorizedAt: &nowMs, ExpiresAt: &exp}
	}
	if err := tx.Commit(); err != nil {
		return AutoRetryStatus{}, err
	}
	return out, nil
}

type queryable interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func querySingleOrderTx(ctx context.Context, q queryable, idOrNumber string) (Summary, error) {
	var row Summary
	var body, prepRaw sql.NullString
	var archived, leaseExpires sql.NullInt64
	var leaseWorker, prepHash sql.NullString
	var err error
	if _, uErr := uuid.Parse(idOrNumber); uErr == nil {
		err = q.QueryRowContext(ctx,
			`SELECT id, CASE WHEN public_number > 0 THEN public_number ELSE number END, number_cycle,
			        body, state, created_at, archived_at, lease_worker, lease_expires_at, preparation_hash
			 FROM production_orders WHERE id=?`,
			idOrNumber,
		).Scan(&row.ID, &row.Number, &row.Cycle, &body, &row.State, &row.CreatedAt, &archived, &leaseWorker, &leaseExpires, &prepHash)
	} else {
		err = q.QueryRowContext(ctx,
			`SELECT p.id, CASE WHEN p.public_number > 0 THEN p.public_number ELSE p.number END, p.number_cycle,
			        p.body, p.state, p.created_at, p.archived_at, p.lease_worker, p.lease_expires_at, p.preparation_hash
			 FROM production_orders p
			 WHERE p.number_cycle = COALESCE((SELECT CAST(value AS INTEGER) FROM application_metadata WHERE key='orders_cycle'), 0)
			   AND (p.public_number = CAST(? AS INTEGER) OR p.number = CAST(? AS INTEGER))`,
			idOrNumber, idOrNumber,
		).Scan(&row.ID, &row.Number, &row.Cycle, &body, &row.State, &row.CreatedAt, &archived, &leaseWorker, &leaseExpires, &prepHash)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{}, security.NotFound("Pedido não encontrado.")
	}
	if err != nil {
		return Summary{}, err
	}
	_ = prepRaw
	if archived.Valid {
		v := archived.Int64
		row.ArchivedAt = &v
	}
	if leaseWorker.Valid && leaseExpires.Valid {
		row.Lease = &OrderLease{Worker: leaseWorker.String, ExpiresAt: leaseExpires.Int64}
	}
	if prepHash.Valid {
		v := prepHash.String
		row.PreparationHash = &v
	}
	if body.Valid {
		var draft OrderDraft
		if uErr := json.Unmarshal([]byte(body.String), &draft); uErr == nil {
			row.Name = draft.Name
			row.ProductItems = draft.Products
		}
	}
	return row, nil
}
