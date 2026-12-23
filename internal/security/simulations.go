package security

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
)

// Simulation records a signed synthetic simulation execution lifecycle.
type Simulation struct {
	ID           string `json:"id"`
	ClientID     string `json:"clientId"`
	ConnectionID string `json:"connectionId"`
	RequestID    string `json:"requestId"`
	DurationMs   int64  `json:"durationMs"`
	State        string `json:"state"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// SimulationStore reads and writes synthetic simulation traces in SQLite.
type SimulationStore struct {
	db *sql.DB
}

// NewSimulationStore creates a SimulationStore.
func NewSimulationStore(database *sql.DB) *SimulationStore {
	return &SimulationStore{db: database}
}

// Create records a new simulation in 'sent' state idempotently by (clientId, requestId).
func (s *SimulationStore) Create(ctx context.Context, clientID, connectionID, requestID string, durationMs, nowMs int64) (Simulation, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Simulation{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var existing Simulation
	err = tx.QueryRowContext(ctx,
		`SELECT id, client_id, connection_id, request_id, duration_ms, state, created_at, updated_at
		 FROM simulations WHERE client_id=? AND request_id=?`,
		clientID, requestID,
	).Scan(&existing.ID, &existing.ClientID, &existing.ConnectionID, &existing.RequestID, &existing.DurationMs, &existing.State, &existing.CreatedAt, &existing.UpdatedAt)
	if err == nil {
		_ = tx.Commit()
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Simulation{}, false, err
	}

	sim := Simulation{
		ID:           uuid.NewString(),
		ClientID:     clientID,
		ConnectionID: connectionID,
		RequestID:    requestID,
		DurationMs:   durationMs,
		State:        "sent",
		CreatedAt:    nowMs,
		UpdatedAt:    nowMs,
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO simulations (id, client_id, connection_id, request_id, duration_ms, state, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, 'sent', ?, ?)`,
		sim.ID, sim.ClientID, sim.ConnectionID, sim.RequestID, sim.DurationMs, sim.CreatedAt, sim.UpdatedAt,
	); err != nil {
		return Simulation{}, false, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO simulation_events (simulation_id, state, at, reason) VALUES (?, 'sent', ?, 'dispatched')`,
		sim.ID, nowMs,
	); err != nil {
		return Simulation{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Simulation{}, false, err
	}
	return sim, true, nil
}

// Transition updates a simulation state and appends an audit event.
func (s *SimulationStore) Transition(ctx context.Context, simulationID, state, reason string, nowMs int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE simulations SET state=?, updated_at=? WHERE id=?`,
		state, nowMs, simulationID,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return NotFound("Simulação não encontrada.")
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO simulation_events (simulation_id, state, at, reason) VALUES (?, ?, ?, ?)`,
		simulationID, state, nowMs, reason,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// InterruptConnection marks non-terminal simulations on a disconnected socket as interrupted.
func (s *SimulationStore) InterruptConnection(ctx context.Context, connectionID string, nowMs int64) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM simulations WHERE connection_id=? AND state IN ('sent','running')`,
		connectionID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.Transition(ctx, id, "interrupted", "connection_closed", nowMs); err != nil {
			return err
		}
	}
	return nil
}

// List returns recent simulation traces ordered newest first.
func (s *SimulationStore) List(ctx context.Context) ([]Simulation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, client_id, connection_id, request_id, duration_ms, state, created_at, updated_at
		 FROM simulations ORDER BY created_at DESC LIMIT 50`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Simulation{}
	for rows.Next() {
		var sEntry Simulation
		if err := rows.Scan(
			&sEntry.ID, &sEntry.ClientID, &sEntry.ConnectionID, &sEntry.RequestID,
			&sEntry.DurationMs, &sEntry.State, &sEntry.CreatedAt, &sEntry.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, sEntry)
	}
	return out, rows.Err()
}
