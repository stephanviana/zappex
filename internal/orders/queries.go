package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"flashflow/internal/materials"
)

type rawOrderBody struct {
	PreparationMode string          `json:"preparationMode,omitempty"`
	Name            string          `json:"name"`
	Products        json.RawMessage `json:"products"`
	VideoModel      string          `json:"videoModel"`
	ImageModel      string          `json:"imageModel"`
}

type rawPreparedOrder struct {
	Manifests []struct {
		Tasks []struct {
			ReuseImageFrom string `json:"reuseImageFrom"`
		} `json:"tasks"`
	} `json:"manifests"`
}

type schemaCapabilities struct {
	hasLeaseColumns      bool
	hasPreparation       bool
	hasOrderDispatches   bool
	hasDispatchClosures  bool
	hasQueueTasks        bool
	hasTaskSubstitutions bool
	hasModelReplacements bool
	hasMaterials         bool
}

func detectCapabilities(ctx context.Context, database *sql.DB) schemaCapabilities {
	cols := tableColumns(ctx, database, "production_orders")
	return schemaCapabilities{
		hasLeaseColumns:      cols["lease_worker"] && cols["lease_expires_at"],
		hasPreparation:       cols["preparation"] && cols["preparation_hash"],
		hasOrderDispatches:   hasTable(ctx, database, "order_dispatches") && hasTable(ctx, database, "dispatch_commands"),
		hasDispatchClosures:  hasTable(ctx, database, "dispatch_closures"),
		hasQueueTasks:        hasTable(ctx, database, "queue_tasks"),
		hasTaskSubstitutions: hasTable(ctx, database, "queue_task_substitutions"),
		hasModelReplacements: hasTable(ctx, database, "order_model_replacements"),
		hasMaterials:         hasTable(ctx, database, "materials"),
	}
}

func hasTable(ctx context.Context, database *sql.DB, name string) bool {
	var count int
	err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", name).Scan(&count)
	return err == nil && count > 0
}

func tableColumns(ctx context.Context, database *sql.DB, table string) map[string]bool {
	cols := map[string]bool{}
	rows, err := database.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return cols
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt sql.NullString
		var pk int
		if rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk) == nil {
			cols[name] = true
		}
	}
	return cols
}

func readOrders(ctx context.Context, database *sql.DB) ([]Summary, error) {
	caps := detectCapabilities(ctx, database)
	selectCols := "id, public_number, number_cycle, body, state, created_at, archived_at"
	if caps.hasLeaseColumns {
		selectCols += ", lease_worker, lease_expires_at"
	}
	if caps.hasPreparation {
		selectCols += ", preparation, preparation_hash"
	}
	query := fmt.Sprintf(
		`SELECT %s FROM production_orders
		WHERE archived_at IS NULL
		  AND number_cycle=(SELECT CAST(value AS INTEGER) FROM application_metadata WHERE key='orders_cycle')
		ORDER BY CASE state WHEN 'awaiting-preparation' THEN 0 WHEN 'preparing' THEN 0 WHEN 'prepared' THEN 1 WHEN 'dispatched' THEN 2 ELSE 3 END, number DESC LIMIT 200`,
		selectCols,
	)
	rows, err := database.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("banco incompatível com a consulta de pedidos desta versão")
	}
	defer rows.Close()

	type scannedRow struct {
		id              string
		number          int
		cycle           int
		body            string
		state           string
		createdAt       int64
		archivedAt      sql.NullInt64
		leaseWorker     sql.NullString
		leaseExpiresAt  sql.NullInt64
		preparation     sql.NullString
		preparationHash sql.NullString
	}
	var scanned []scannedRow
	for rows.Next() {
		var r scannedRow
		dest := []any{&r.id, &r.number, &r.cycle, &r.body, &r.state, &r.createdAt, &r.archivedAt}
		if caps.hasLeaseColumns {
			dest = append(dest, &r.leaseWorker, &r.leaseExpiresAt)
		}
		if caps.hasPreparation {
			dest = append(dest, &r.preparation, &r.preparationHash)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("pedido local incompatível")
		}
		scanned = append(scanned, r)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("consulta local interrompida")
	}

	summaries := make([]Summary, 0, len(scanned))
	for _, r := range scanned {
		summary, err := buildSummary(ctx, database, caps, r.id, r.number, r.cycle, r.body, r.state, r.createdAt, r.archivedAt, r.leaseWorker, r.leaseExpiresAt, r.preparation, r.preparationHash)
		if err != nil {
			return nil, err
		}
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

func readSingleOrder(ctx context.Context, database *sql.DB, idOrNumber string) (Summary, error) {
	caps := detectCapabilities(ctx, database)
	selectCols := "id, public_number, number_cycle, body, state, created_at, archived_at"
	if caps.hasLeaseColumns {
		selectCols += ", lease_worker, lease_expires_at"
	}
	if caps.hasPreparation {
		selectCols += ", preparation, preparation_hash"
	}
	var row *sql.Row
	if num, err := strconv.Atoi(strings.TrimSpace(idOrNumber)); err == nil && num > 0 {
		cycle, cerr := currentOrderCycle(ctx, database)
		if cerr != nil {
			return Summary{}, cerr
		}
		row = database.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM production_orders WHERE public_number=? AND number_cycle=?", selectCols), num, cycle)
	} else {
		row = database.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM production_orders WHERE id=?", selectCols), idOrNumber)
	}

	var id, body, state string
	var number, cycle int
	var createdAt int64
	var archivedAt, leaseExpiresAt sql.NullInt64
	var leaseWorker, preparation, preparationHash sql.NullString
	dest := []any{&id, &number, &cycle, &body, &state, &createdAt, &archivedAt}
	if caps.hasLeaseColumns {
		dest = append(dest, &leaseWorker, &leaseExpiresAt)
	}
	if caps.hasPreparation {
		dest = append(dest, &preparation, &preparationHash)
	}
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Summary{}, fmt.Errorf("pedido não encontrado")
		}
		return Summary{}, fmt.Errorf("pedido local incompatível")
	}
	return buildSummary(ctx, database, caps, id, number, cycle, body, state, createdAt, archivedAt, leaseWorker, leaseExpiresAt, preparation, preparationHash)
}

func buildSummary(
	ctx context.Context,
	database *sql.DB,
	caps schemaCapabilities,
	id string,
	number int,
	cycle int,
	bodyRaw string,
	rawState string,
	createdAt int64,
	archivedAt sql.NullInt64,
	leaseWorker sql.NullString,
	leaseExpiresAt sql.NullInt64,
	preparationRaw sql.NullString,
	preparationHash sql.NullString,
) (Summary, error) {
	var parsed rawOrderBody
	if err := json.Unmarshal([]byte(bodyRaw), &parsed); err != nil {
		return Summary{}, fmt.Errorf("pedido local incompatível")
	}
	var products []OrderProduct
	var rawProducts []json.RawMessage
	_ = json.Unmarshal(parsed.Products, &rawProducts)
	if err := json.Unmarshal(parsed.Products, &products); err != nil || len(products) != len(rawProducts) {
		products = []OrderProduct{}
	}
	productCount := len(rawProducts)
	if len(products) > 0 {
		productCount = len(products)
	}

	dispatches := []DispatchSummary{}
	if caps.hasOrderDispatches {
		var err error
		dispatches, err = readDispatches(ctx, database, caps, id)
		if err != nil {
			return Summary{}, err
		}
	}

	counts := map[string]int{}
	if caps.hasOrderDispatches && caps.hasQueueTasks {
		var err error
		counts, err = readQueueCounts(ctx, database, caps, id)
		if err != nil {
			return Summary{}, err
		}
	}

	var prep *rawPreparedOrder
	if preparationRaw.Valid && strings.TrimSpace(preparationRaw.String) != "" {
		var p rawPreparedOrder
		if json.Unmarshal([]byte(preparationRaw.String), &p) == nil {
			prep = &p
		}
	}
	// Older preparations carry their manifests. Go publications keep the
	// compiled manifests on dispatch_commands instead. Never infer the plan
	// from the number of tasks that happened to reach the executor.
	if len(dispatches) > 0 && (prep == nil || len(prep.Manifests) == 0) {
		var raw string
		err := database.QueryRowContext(ctx, `SELECT json_object('manifests',
			json_group_array(json_extract(c.body,'$.manifest')))
			FROM order_dispatches d JOIN dispatch_commands c ON c.id=d.dispatch_id
			WHERE d.order_id=?`, id).Scan(&raw)
		if err != nil {
			return Summary{}, err
		}
		prep = &rawPreparedOrder{}
		if err := json.Unmarshal([]byte(raw), prep); err != nil {
			return Summary{}, err
		}
	}

	var replacement *ModelReplacement
	if caps.hasModelReplacements {
		var rep ModelReplacement
		err := database.QueryRowContext(ctx, "SELECT id, image_model, authorized_at FROM order_model_replacements WHERE order_id=? ORDER BY authorized_at DESC LIMIT 1", id).Scan(&rep.ID, &rep.ImageModel, &rep.AuthorizedAt)
		if err == nil {
			replacement = &rep
		}
	}

	partiallyCompleted := false
	state := rawState
	nowMs := time.Now().UnixMilli()
	if state == "preparing" && (!leaseExpiresAt.Valid || leaseExpiresAt.Int64 <= nowMs) {
		state = "awaiting-preparation"
	}
	if state == "dispatched" {
		state, partiallyCompleted = resolveDispatchedState(ctx, database, caps, id, prep, dispatches, counts)
	}

	var lease *OrderLease
	if state == "preparing" && leaseWorker.Valid && leaseExpiresAt.Valid {
		lease = &OrderLease{Worker: leaseWorker.String, ExpiresAt: leaseExpiresAt.Int64}
	}

	orderMaterials := []materials.Material{}
	if caps.hasMaterials && len(products) > 0 {
		orderMaterials = readOrderMaterials(ctx, database, products)
	}

	var archivedPtr *int64
	if archivedAt.Valid {
		val := archivedAt.Int64
		archivedPtr = &val
	}
	var prepHashPtr *string
	if preparationHash.Valid {
		val := preparationHash.String
		prepHashPtr = &val
	}

	effectiveImg := parsed.ImageModel
	if replacement != nil {
		effectiveImg = replacement.ImageModel
	}

	summary := Summary{PartiallyCompleted: partiallyCompleted,
		ID:                  id,
		Number:              number,
		Cycle:               cycle,
		Name:                parsed.Name,
		PreparationMode:     parsed.PreparationMode,
		State:               state,
		CreatedAt:           createdAt,
		ArchivedAt:          archivedPtr,
		Products:            productCount,
		ImageModel:          parsed.ImageModel,
		VideoModel:          parsed.VideoModel,
		EffectiveImageModel: effectiveImg,
		ProductItems:        products,
		Materials:           orderMaterials,
		Dispatches:          dispatches,
		Counts:              counts,
		GenerationCounts:    computeGenerationCounts(prep),
		ModelReplacement:    replacement,
		Lease:               lease,
		PreparationHash:     prepHashPtr,
	}
	if preparationRaw.Valid {
		var captured OrderPublication
		if json.Unmarshal([]byte(preparationRaw.String), &captured) == nil {
			for _, product := range captured.Products {
				for _, variation := range product.Variations {
					entry := VariationPlanItem{ID: variation.ID, ProductID: product.ID, Name: variation.Name, Format: variation.Format}
					if variation.CloneVideo != nil {
						entry.VideoReferenceID = variation.CloneVideo.MaterialID
						entry.CloneMode = variation.CloneVideo.Mode
					}
					summary.capturedPlan = append(summary.capturedPlan, entry)
				}
			}
		}
	}
	summary.Clearable = canClearOrder(summary)
	return summary, nil
}
