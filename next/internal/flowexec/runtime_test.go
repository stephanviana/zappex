package flowexec

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/queue"
	"github.com/google/uuid"
)

func TestRuntimeStatusDoesNotCreateIdentityOrLaunch(t *testing.T) {
	home := t.TempDir()
	runtime := NewRuntime(func() (browser.Config, error) {
		return browser.Config{Home: home, Profile: filepath.Join(home, "chrome-profile")}, nil
	}, func() string { return "http://127.0.0.1:4319" })
	snapshot, err := runtime.Status(context.Background())
	if err != nil || snapshot.State != "browser-closed" {
		t.Fatalf("unexpected snapshot %#v %v", snapshot, err)
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 0 {
		t.Fatal("read created identity or browser state")
	}
}

func validCommand() queue.FlowExecuteMessage {
	return queue.FlowExecuteMessage{Type: "flow-execute", TaskID: uuid.NewString(), AttemptID: uuid.NewString(), Flow: queue.FlowSettings{ProjectID: uuid.NewString(), Driver: "browser-ui", MaxVideoCredits: 25, Output: &queue.FlowOutput{}, Approval: queue.FlowApproval{ApprovedAt: time.Now().UnixMilli(), ImageGenerations: 1, VideoGenerations: 1}}}
}
func TestTakeRejectsMissingBudgetBeforeBrowserOrReceipt(t *testing.T) {
	for _, edit := range []func(*queue.FlowExecuteMessage){func(c *queue.FlowExecuteMessage) { c.Flow.Approval.VideoGenerations = 0 }, func(c *queue.FlowExecuteMessage) { c.SourceImage = &queue.SourceImage{MediaID: "source"} }, func(c *queue.FlowExecuteMessage) { c.Flow.Driver = "retired" }} {
		c := validCommand()
		edit(&c)
		home := t.TempDir()
		var event queue.QueueProgressMessage
		ExecuteTake(context.Background(), browser.Config{Home: home}, c, func(value any) error { raw, _ := json.Marshal(value); return json.Unmarshal(raw, &event) })
		if event.State != "failed" || event.Error == nil || !event.Error.NotSubmitted {
			t.Fatalf("invalid budget was not safely rejected: %#v", event)
		}
		entries, _ := os.ReadDir(home)
		if len(entries) != 0 {
			t.Fatal("invalid command accessed browser state")
		}
	}
}
func TestImmutableReceiptsNeverOverwriteDifferentContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipt.json")
	if err := writeImmutable(path, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := writeImmutable(path, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := writeImmutable(path, []byte("changed")); err == nil {
		t.Fatal("receipt replaced")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "original" {
		t.Fatal("receipt mutated")
	}
}
