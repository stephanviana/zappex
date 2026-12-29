package desktop

import (
	"context"
	"time"

	"zappex/internal/db"
	"zappex/internal/queue"
	"zappex/internal/security"
)

type TakeReceiptHistory struct {
	Attempts    []queue.TaskAttempt    `json:"attempts"`
	Checkpoints []queue.TaskCheckpoint `json:"checkpoints"`
}

// TakeReceipts reads recorded evidence without changing or resuming the attempt.
func (s *Service) TakeReceipts(clientID, taskID string) (TakeReceiptHistory, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadOnly(s.paths.DatabasePath)
	if err != nil {
		return TakeReceiptHistory{}, err
	}
	defer database.Close()
	q := queue.NewQueueDatabase(database)
	task, err := q.GetTask(ctx, taskID)
	if err != nil {
		return TakeReceiptHistory{}, err
	}
	if task.ClientID != clientID {
		return TakeReceiptHistory{}, security.Conflict("O take não pertence ao executor selecionado.")
	}
	attempts, err := q.ListAttempts(ctx, taskID)
	if err != nil {
		return TakeReceiptHistory{}, err
	}
	checkpoints, err := q.ListCheckpoints(ctx, taskID)
	return TakeReceiptHistory{Attempts: attempts, Checkpoints: checkpoints}, err
}
