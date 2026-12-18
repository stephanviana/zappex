package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/queue"
	"github.com/coder/websocket"
	"github.com/google/uuid"
)

func reportSyntheticDownload(t *testing.T, conn *websocket.Conn, cmd queue.FlowExecuteMessage) {
	t.Helper()
	send := func(msg any) {
		raw, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Write(context.Background(), websocket.MessageText, raw); err != nil {
			t.Fatal(err)
		}
	}
	result := &queue.QueueResult{FilePath: "C:/Downloads/Flow/Videos/01-Gancho.mp4", FileSize: 12345, CompletedAt: time.Now().UnixMilli(), ImageMediaID: "IMG_WS_1", VideoMediaID: "VID_WS_1", OperationID: "OP_WS_1", DownloadID: uuid.NewString()}
	if cmd.Flow.Output != nil {
		result.FilePath = "C:/Downloads/Flow/" + cmd.Flow.Output.Directory + "/" + cmd.Flow.Output.Filename
		result.RelativePath = "Flow/" + cmd.Flow.Output.Directory + "/" + cmd.Flow.Output.Filename
	}
	progress := queue.QueueProgressMessage{Type: "queue-progress", TaskID: cmd.TaskID, AttemptID: cmd.AttemptID, State: "download_pending", GenerationID: "flow-" + cmd.AttemptID}
	for _, cp := range []queue.QueueCheckpointMessage{
		{Stage: "reference_uploaded", MediaID: "ref1"},
		{Stage: "image_generated", MediaID: result.ImageMediaID},
		{Stage: "video_submitted", OperationID: result.OperationID},
		{Stage: "video_ready", MediaID: result.VideoMediaID},
		{Stage: "download_started", DownloadID: result.DownloadID},
	} {
		if cp.Stage == "download_started" {
			send(progress)
		}
		cp.Type = "queue-checkpoint"
		cp.TaskID = cmd.TaskID
		cp.AttemptID = cmd.AttemptID
		send(cp)
	}
	progress.State = "completed"
	progress.Result = result
	send(progress)
}
