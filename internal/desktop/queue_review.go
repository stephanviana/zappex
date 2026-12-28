package desktop

import (
	"context"
	"time"

	"flashflow/internal/db"
	"flashflow/internal/queue"
	"flashflow/internal/security"
	"github.com/google/uuid"
)

// ResolveTake records a decision for one revision without scheduling a retry.
func (s *Service) ResolveTake(clientID, taskID string, revision int, outcome string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, s.paths.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	if _, err = security.NewClientStore(database).Authorized(ctx, clientID, security.BrowserExecutorID); err != nil {
		return err
	}
	_, err = queue.NewQueueMutations(queue.NewQueueDatabase(database)).Action(ctx, clientID, queue.QueueActionRequest{
		Action: "resolve", RequestID: uuid.NewString(), TaskID: taskID, ExpectedRevision: revision, Outcome: outcome, Note: "Decisão registrada no painel de Conexões.",
	}, time.Now().UnixMilli(), "desktop", nil)
	return err
}

// RecoverTakeDownload only consumes the operation recorded by the executor.
func (s *Service) RecoverTakeDownload(clientID, taskID string, revision int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	id, err := s.authorizeRecovery(ctx, clientID, taskID, revision)
	if err != nil {
		return err
	}
	_, err = s.flow.RecoverDownload(ctx, id)
	return err
}

func (s *Service) authorizeRecovery(ctx context.Context, clientID, taskID string, revision int) (string, error) {
	database, err := db.OpenReadWrite(ctx, s.paths.DatabasePath)
	if err != nil {
		return "", err
	}
	defer database.Close()
	if _, err = security.NewClientStore(database).Authorized(ctx, clientID, security.BrowserExecutorID); err != nil {
		return "", err
	}
	q := queue.NewQueueDatabase(database)
	task, err := q.GetTask(ctx, taskID)
	if err != nil {
		return "", err
	}
	if task.ClientID != clientID || task.State != "uncertain" || task.Revision != revision {
		return "", security.Conflict("Confira o executor e atualize a revisão do take.")
	}
	// A previous click may have authorized the download before Chrome connected.
	summary, err := queue.NewQueueRepository(q).SummaryByID(ctx, taskID)
	if err != nil {
		return "", err
	}
	if summary.Revision == revision && summary.Review != nil && summary.Review.RecoveryState == "authorized" {
		return summary.Review.RecoveryID, nil
	}
	record, err := queue.NewDownloadRecoveries(q).Authorize(ctx, taskID, queue.DownloadRecoveryApproval{
		RequestID: uuid.NewString(), ExpectedRevision: revision, UserAuthorized: true,
	}, time.Now().UnixMilli())
	return record.ID, err
}
