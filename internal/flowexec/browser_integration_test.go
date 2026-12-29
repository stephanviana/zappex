package flowexec

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"zappex/internal/browser"
	"zappex/internal/queue"
)

func fixtureBrowser(t *testing.T, project string) browser.Config {
	t.Helper()
	if os.Getenv("ZAPPEX_BROWSER_TEST") != "1" {
		t.Skip("Use pnpm test:executor para executar Chromium isolado.")
	}
	home := t.TempDir()
	cfg := browser.Config{Home: home, Profile: filepath.Join(home, "profile"), DownloadsDir: filepath.Join(home, "downloads")}
	command := exec.Command("node", "../../test/flow-fixture.mjs", cfg.Profile, project)
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	command.Stderr = os.Stderr
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Signal(os.Interrupt); _ = command.Wait() })
	ready := make(chan bool, 1)
	go func() { ready <- bufio.NewScanner(stdout).Scan() }()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("Fixture não iniciou")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Fixture não iniciou em 20 s")
	}
	return cfg
}

func TestNativeTakeInIsolatedChrome(t *testing.T) {
	command := validCommand()
	command.AttemptNumber = 1
	command.Flow.ImageModel = "BELUGA_THINKING_MED"
	command.Flow.VideoModel = "veo_3_1_i2v_lite"
	command.Flow.Aspect = "9:16"
	command.Flow.Output = &queue.FlowOutput{Root: "Flow", Directory: "Videos/product--fixture", Filename: "01-Gancho.mp4"}
	command.Original.ImagePrompt = "Synthetic image prompt"
	command.Original.VideoPrompt = "Synthetic video prompt"
	cfg := fixtureBrowser(t, command.Flow.ProjectID)
	client, _, err := browser.ConnectExisting(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	page, _, err := client.SelectOrOpenFlowPage(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	image, err := ReadRPCImage(context.Background(), page, command.Flow.ProjectID, "frame")
	if err != nil || image == nil {
		found, lookupErr := ReadBrowserRPC(context.Background(), page, FlowRPCRequest{RPCID: "Zzl0ze", ProjectID: command.Flow.ProjectID, MediaKind: "image", SourceMediaID: "frame", Payload: []any{"projects/" + command.Flow.ProjectID}})
		t.Fatalf("RPC image lookup failed: %#v %v lookup=%#v %v", image, err, found, lookupErr)
	}
	listing, err := InspectAssets(context.Background(), page, command.Flow.ProjectID, "project", "frame", 1, 0)
	if err != nil || len(listing.Assets) != 1 || listing.Assets[0].MediaID != "frame" {
		t.Fatalf("RPC lookup depended on grid or listing limit: %#v %v", listing, err)
	}
	if _, err = InspectAssets(context.Background(), page, uuid.NewString(), "project", "", 1, 0); err == nil {
		t.Fatal("read navigated to a different project")
	}
	if _, err = ReadBrowserRPC(context.Background(), page, FlowRPCRequest{RPCID: "ogiZ0b", ProjectID: command.Flow.ProjectID}); err == nil {
		t.Fatal("direct generation RPC was allowed")
	}
	if _, err = resolveModelLabel(context.Background(), page, "image", "removed-model"); err == nil {
		t.Fatal("retired model was silently substituted")
	}
	_ = client.Close()
	raw := []byte("synthetic verified material")
	digest := sha256.Sum256(raw)
	command.Flow.Reference = queue.FlowReference{AssetID: uuid.NewString(), Name: "fixture.png", MIME: "image/png", Bytes: int64(len(raw)), SHA256: hex.EncodeToString(digest[:])}
	path := filepath.Join(cfg.Home, "references", command.Flow.Reference.AssetID+".bin")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, reuse := range []bool{false, true} {
		name := "generator"
		if reuse {
			name = "reuse"
		}
		t.Run(name, func(t *testing.T) {
			command.TaskID = uuid.NewString()
			command.AttemptID = uuid.NewString()
			if reuse {
				command.SourceImage = &queue.SourceImage{TaskID: uuid.NewString(), MediaID: "frame"}
				command.Flow.Approval.ImageGenerations = 0
				command.Flow.Output.Filename = "02-Body.mp4"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			var last queue.QueueProgressMessage
			var checkpoints []string
			var referenceAt, imageAt time.Time
			ExecuteTake(ctx, cfg, command, func(value any) error {
				switch event := value.(type) {
				case queue.QueueProgressMessage:
					last = event
				case queue.QueueCheckpointMessage:
					checkpoints = append(checkpoints, event.Stage)
					switch event.Stage {
					case "reference_uploaded":
						referenceAt = time.Now()
					case "image_generated", "image_reused":
						imageAt = time.Now()
						if !reuse && (referenceAt.IsZero() || imageAt.Sub(referenceAt) < 20*time.Second) {
							t.Error("image generation started too soon after upload")
						}
					case "video_submitted":
						if imageAt.IsZero() || time.Since(imageAt) < 30*time.Second {
							t.Error("video generation started too soon after frame confirmation")
						}
					}
				}
				return nil
			})
			if last.State != "completed" {
				t.Fatalf("take ended as %s: %#v; checkpoints %v", last.State, last.Error, checkpoints)
			}
			expected := 5
			if reuse {
				expected = 4
				if checkpoints[0] != "image_reused" {
					t.Fatal(checkpoints)
				}
			}
			if len(checkpoints) != expected || last.Result == nil || last.Result.DownloadID == nil || last.Result.FileSize != 24 {
				t.Fatalf("invalid confirmed result %#v / %v", last, checkpoints)
			}
			if _, err := os.Stat(last.Result.FilePath); err != nil {
				t.Fatal(err)
			}
			if err := NewAttemptReceipts(cfg.Home).Record(command.AttemptID); err == nil {
				t.Fatal("received attempt could be repeated")
			}
		})
	}
	t.Run("download-only-recovery", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		client, _, err := browser.ConnectExisting(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		page, _, err := client.SelectOrOpenFlowPage(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		var before, after []string
		_ = page.Eval(ctx, "window.calls", &before)
		if len(before) != 4 || before[0] != "maseQ" || before[1] != "ogiZ0b" || before[2] != "eb1hJf" || before[3] != "eb1hJf" {
			t.Fatalf("generation budgets or reuse changed: %v", before)
		}
		var hidden bool
		if err := page.Eval(ctx, `(()=>{const fields=document.querySelectorAll('textarea,[contenteditable]');fields.forEach(e=>e.style.display='none');return fields.length>0})()`, &hidden); err != nil || !hidden {
			t.Fatal("fixture did not hide composer", err)
		}
		if snap, err := browser.InspectSession(ctx, page); err != nil || snap.State == "ready" {
			t.Fatal("recovery should not require the editor", err)
		}
		var actions []string
		result, err := recoverVideo(ctx, page, cfg.DownloadsDir, queue.DownloadRecoveryCommand{AttemptID: uuid.NewString(), ProjectID: command.Flow.ProjectID, ImageMediaID: "frame", OperationID: "video-operation", Output: &queue.FlowOutput{Root: "Flow", Directory: "Videos/product--fixture", Filename: "03-CTA.mp4"}}, func(action queue.DownloadRecoveryAction) error { actions = append(actions, action.Action); return nil })
		_ = page.Eval(ctx, "window.calls", &after)
		if err != nil || result == nil || result.FileSize != 24 || len(actions) != 2 || len(before) != len(after) {
			t.Fatalf("recovery generated media or failed: %#v %v %v %v / %v", result, err, actions, before, after)
		}
	})
	t.Run("updated-home", func(t *testing.T) {
		client, _, err := browser.ConnectExisting(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		page, _, err := client.SelectOrOpenFlowPage(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		for _, layout := range []string{"direct", "projects-tour", "ambiguous"} {
			t.Run(layout, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if err := page.Navigate(ctx, browser.FlowHomeURL); err != nil {
					t.Fatal(err)
				}
				create := `<button onclick="location.href='/project/` + command.Flow.ProjectID + `?hl=en'">New project</button>`
				html := create
				if layout == "projects-tour" {
					html = `<button role="tab">Projects</button><div id="projects"></div><flow-home-walkthrough-card style="position:fixed;inset:0;background:white;z-index:20"><button onclick="this.parentElement.remove()">Skip</button></flow-home-walkthrough-card>`
				}
				if layout == "ambiguous" {
					html = create + create
				}
				if err := page.CallJS(ctx, `(html,create)=>{document.body.innerHTML=html;const tab=document.querySelector('[role="tab"]');if(tab)tab.onclick=()=>{tab.setAttribute("aria-selected","true");document.getElementById("projects").innerHTML=create}}`, []any{html, create}, nil); err != nil {
					t.Fatal(err)
				}
				id, err := CreateProjectOnHome(ctx, page, "synthetic")
				if layout == "ambiguous" {
					known, ok := AsExecutionError(err)
					if !ok || !known.NotSubmitted {
						t.Fatalf("ambiguous control sent creation: %s %v", id, err)
					}
				} else if err != nil || id != command.Flow.ProjectID {
					t.Fatalf("creation %s %v", id, err)
				}
			})
		}
	})
}
