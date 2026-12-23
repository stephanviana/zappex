package queue

import (
	"testing"

	"github.com/google/uuid"
)

func TestReusedImageDownloadMustMatchDestinationAndCheckpoints(t *testing.T) {
	guid := uuid.NewString()
	flow := &FlowSettings{Output: &FlowOutput{Root: "Flow", Directory: "Videos/product", Filename: "03-CTA.mp4"}}
	steps := []QueueCheckpointMessage{
		{Stage: "image_reused", MediaID: "IMG", SourceTaskID: uuid.NewString()},
		{Stage: "video_submitted", OperationID: "OP"},
		{Stage: "video_ready", MediaID: "VID"},
		{Stage: "download_started", DownloadID: guid},
	}
	result := QueueResult{ImageMediaID: "IMG", OperationID: "OP", VideoMediaID: "VID", DownloadID: guid,
		FileSize: 1024, CompletedAt: 2000, FilePath: `C:\Downloads\Flow\Videos\product\03-CTA.mp4`, RelativePath: "Flow/Videos/product/03-CTA.mp4"}
	if err := matchCheckpoints(flow, steps, &result); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*QueueResult){
		"path":      func(r *QueueResult) { r.FilePath = "C:/Downloads/Flow/03-CTA.mp4" },
		"image":     func(r *QueueResult) { r.ImageMediaID = "foreign" },
		"operation": func(r *QueueResult) { r.OperationID = "foreign" },
		"video":     func(r *QueueResult) { r.VideoMediaID = "foreign" },
		"size":      func(r *QueueResult) { r.FileSize = 0 },
		"guid":      func(r *QueueResult) { r.DownloadID = 123 },
	} {
		invalid := result
		change(&invalid)
		if err := matchCheckpoints(flow, steps, &invalid); err == nil {
			t.Errorf("accepted invalid %s", name)
		}
	}
}
