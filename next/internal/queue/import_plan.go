package queue

import (
	"fmt"
	"regexp"
	"strings"

	"flow-batch-automator/desktop/internal/batches"
)

// ApprovedTasks is shared by the executor and the API that checks its import.
func ApprovedTasks(cmd batches.DispatchCommand, batch batches.Batch, refs map[string]FlowReference) []TaskInput {
	keys := map[string]string{}
	for _, take := range cmd.Manifest.Tasks {
		keys[take.ID], _ = batches.StableImportID([]string{"flow-import-v1", batch.ID, cmd.Manifest.ID, take.ID})
	}
	tasks := []TaskInput{}
	for _, take := range cmd.Manifest.Tasks {
		images := 1
		if take.ReuseImageFrom != "" {
			images = 0
		}
		flow := &FlowSettings{BatchID: batch.ID, ProjectID: *batch.ProjectID, ImageModel: take.ImageModel, VideoModel: take.VideoModel, Aspect: take.Aspect,
			Driver: "browser-ui", MaxVideoCredits: 25, Reference: refs[take.ID], ImageSourceTaskKey: keys[take.ReuseImageFrom],
			Approval: FlowApproval{ApprovedAt: cmd.Authorization.ApprovedAt, ImageGenerations: images, VideoGenerations: 1}}
		if take.Output != nil {
			flow.Output = &FlowOutput{Root: "Flow", Directory: outputDirectory(batch, take), Filename: take.Output.Filename}
		}
		tasks = append(tasks, TaskInput{TaskKey: keys[take.ID], Product: take.Product, Video: take.Video, Format: take.Aspect, Take: take.Take, References: []any{},
			Original: take.Original, Executor: "google-flow", MaxAttempts: 1, Flow: flow})
	}
	return tasks
}

var unsafeSlug = regexp.MustCompile(`[^a-z0-9]+`)

func outputDirectory(batch batches.Batch, take batches.ImportTake) string {
	slug := func(s string, n int) string {
		s = strings.Trim(unsafeSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
		if len(s) > n {
			s = s[:n]
		}
		s = strings.Trim(s, "-")
		if s == "" {
			return "video"
		}
		return s
	}
	variation := batch.ID[:8] + "-" + strings.ReplaceAll(take.Output.GroupID, "-", "")
	return fmt.Sprintf("Videos/%s--%s--%s", slug(take.Product, 35), slug(strings.Split(take.Video, " · ")[0], 26), variation)
}
