package flowexec

import (
	"context"
	"path/filepath"
	"time"

	"flashflow/internal/browser"
	"flashflow/internal/queue"
	"github.com/google/uuid"
)

// RecoverDownload consumes an existing authorization without submitting any generation.
func (r *Runtime) RecoverDownload(ctx context.Context, recoveryID string) (queue.DownloadRecoveryRecord, error) {
	if _, err := uuid.Parse(recoveryID); err != nil {
		return queue.DownloadRecoveryRecord{}, err
	}
	cfg, err := r.config()
	if err != nil {
		return queue.DownloadRecoveryRecord{}, err
	}
	release, err := browser.ReserveBrowser(cfg.Home)
	if err != nil {
		return queue.DownloadRecoveryRecord{}, err
	}
	defer release()
	api, err := OpenExecutorAPI(cfg.Home, r.apiURL())
	if err != nil {
		return queue.DownloadRecoveryRecord{}, err
	}
	client, _, err := browser.ConnectExisting(ctx, cfg)
	if err != nil {
		return queue.DownloadRecoveryRecord{}, err
	}
	defer client.Close()
	page, _, err := client.SelectOrOpenFlowPage(ctx, "")
	if err != nil {
		return queue.DownloadRecoveryRecord{}, err
	}
	var recovery queue.DownloadRecoveryRecord
	update := func(action queue.DownloadRecoveryAction) error {
		action.RecoveryID = recoveryID
		return api.CallSigned(ctx, "POST", "/api/queue/download-recovery", action, &recovery)
	}
	if err = update(queue.DownloadRecoveryAction{Action: "claim"}); err != nil {
		return recovery, err
	}
	result, err := recoverVideo(ctx, page, cfg.DownloadsDir, recovery.Command, update)
	if err == nil {
		err = update(queue.DownloadRecoveryAction{Action: "complete", Result: result})
	}
	if err != nil {
		// A cancelled browser wait must not strand the local authorization in claimed.
		report, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		failure := queue.DownloadRecoveryAction{RecoveryID: recoveryID, Action: "fail", Code: "download_recovery_unconfirmed"}
		_ = api.CallSigned(report, "POST", "/api/queue/download-recovery", failure, &recovery)
	}
	return recovery, err
}

func recoverVideo(ctx context.Context, page *browser.PageSession, downloads string, command queue.DownloadRecoveryCommand, update func(queue.DownloadRecoveryAction) error) (*queue.QueueResult, error) {
	// On the correct project, the read RPC verifies the origin, project and
	// session itself. Recovering an existing operation needs no editor or click.
	var currentURL string
	if err := page.Eval(ctx, "location.href", &currentURL); err != nil {
		return nil, err
	}
	if command.ProjectID == "" || browser.ParseProjectID(currentURL) != command.ProjectID {
		if _, err := browser.RequireIdleProject(ctx, page, command.ProjectID); err != nil {
			return nil, err
		}
	}
	media, url, err := WaitForRPCVideo(ctx, page, command.ProjectID, command.OperationID)
	if err != nil {
		return nil, err
	}
	if command.VideoMediaID != "" && !SameID(media, command.VideoMediaID) {
		return nil, preflightError("A mídia não corresponde à recuperação autorizada.")
	}
	if err = update(queue.DownloadRecoveryAction{Action: "video_ready", MediaID: media}); err != nil {
		return nil, err
	}
	var checkpointErr error
	downloaded, err := DownloadClip(ctx, page, downloads, command.Output, command.AttemptID, url, func(id string) {
		checkpointErr = update(queue.DownloadRecoveryAction{Action: "download_started", DownloadID: id})
	})
	if err != nil {
		return nil, err
	}
	if checkpointErr != nil {
		return nil, checkpointErr
	}
	relative, err := filepath.Rel(downloads, downloaded.FilePath)
	if err != nil {
		return nil, err
	}
	return &queue.QueueResult{ImageMediaID: command.ImageMediaID, VideoMediaID: media, OperationID: command.OperationID, DownloadID: downloaded.DownloadID, FilePath: downloaded.FilePath, RelativePath: filepath.ToSlash(relative), FileSize: downloaded.FileSize, CompletedAt: time.Now().UnixMilli()}, nil
}
