package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"flashflow/internal/batches"
	"flashflow/internal/browser"
	"flashflow/internal/db"
	"flashflow/internal/flowexec"
	"flashflow/internal/orders"
	"flashflow/internal/paths"
	"flashflow/internal/queue"
	"flashflow/internal/server"
	"github.com/google/uuid"
)

func TestProductionMCPToThreeConfirmedDownloads(t *testing.T) { runProductionDownloads(t, false) }
func TestPanelMCPToThreeConfirmedDownloads(t *testing.T)      { runProductionDownloads(t, true) }

func TestPanelMCPSingleSilentDownload(t *testing.T) { runProductionDownloads(t, true, 1) }

func runProductionDownloads(t *testing.T, panel bool, sizes ...int) {
	expected := 3
	if len(sizes) > 0 {
		expected = sizes[0]
	}
	if os.Getenv("FLASHFLOW_BROWSER_TEST") != "1" {
		t.Skip("Use pnpm test:production para o teste integrado sintético.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	root := t.TempDir()
	browserHome := filepath.Join(root, "browser")
	t.Setenv("FLASHFLOW_HOME", root)
	t.Setenv("FLASHFLOW_BROWSER_HOME", browserHome)
	t.Setenv("FLASHFLOW_BROWSER_PROFILE", "")
	t.Setenv("FLASHFLOW_DOWNLOADS_DIR", filepath.Join(root, "downloads"))
	cfg, err := browser.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	project := uuid.NewString()
	fixture := exec.Command("node", "../../test/flow-fixture.mjs", cfg.Profile, project)
	output, err := fixture.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	fixture.Stderr = os.Stderr
	if err := fixture.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fixture.Process.Signal(os.Interrupt); _ = fixture.Wait() }()
	ready := make(chan bool, 1)
	go func() { ready <- bufio.NewScanner(output).Scan() }()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("fixture failed")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	databasePath := filepath.Join(root, "app.sqlite")
	configuration := server.Config{Addr: "127.0.0.1:0", Paths: paths.DesktopPaths{RootDir: root, DatabasePath: databasePath, LibraryDir: filepath.Join(root, "rules"), MaterialsDir: filepath.Join(root, "materials"), DownloadsDir: cfg.DownloadsDir, VideosDir: filepath.Join(cfg.DownloadsDir, "Flow", "Videos")}}
	srv, err := server.New(ctx, configuration)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer srv.Shutdown(context.Background())
	api, err := flowexec.OpenExecutorAPI(browserHome, srv.BaseURL())
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := api.Pair(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.ClientStore().ApprovePairing(ctx, receipt.RequestID, receipt.Code, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	database, err := db.OpenReadWrite(ctx, databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	mutations := queue.NewQueueMutations(queue.NewQueueDatabase(database))
	if _, err := mutations.Control(ctx, receipt.ClientID, "pause", true); err != nil {
		t.Fatal(err)
	}
	stdio, err := NewFlashFlowServer(srv.BaseURL(), filepath.Join(root, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	inputReader, inputWriter := io.Pipe()
	resultReader, resultWriter := io.Pipe()
	defer inputWriter.Close()
	defer resultReader.Close()
	go func() { _ = stdio.Serve(ctx, inputReader, resultWriter); _ = resultWriter.Close() }()
	scanner := bufio.NewScanner(resultReader)
	scanner.Buffer(make([]byte, 65536), 8<<20)
	rpc := &stdioRPCClient{t: t, writer: inputWriter, reader: scanner}
	rpc.call("initialize", map[string]any{"protocolVersion": "2025-11-25"})
	photo := filepath.Join(root, "ref.png")
	if err := os.WriteFile(photo, pngSample(), 0600); err != nil {
		t.Fatal(err)
	}
	imported := rpc.callTool("flashflow_import_material", map[string]any{"path": photo})
	var material struct {
		Material struct {
			ID string `json:"id"`
		} `json:"material"`
	}
	if err := json.Unmarshal([]byte(imported["content"].([]any)[0].(map[string]any)["text"].(string)), &material); err != nil {
		t.Fatal(err)
	}
	productionID := uuid.NewString()
	var created map[string]any
	if panel {
		created = createPanelFixture(t, ctx, rpc, srv.BaseURL(), configuration.Paths.LibraryDir, productionID, material.Material.ID, expected)
	} else {
		created = rpc.callTool("flashflow_create_production", map[string]any{"production": orders.Production{ID: productionID, Name: "E2E", ReferenceID: material.Material.ID, Scenes: []orders.Scene{
			{ID: "first", Name: "Gancho", ImagePrompt: "Synthetic image prompt", VideoPrompt: "Synthetic video prompt"},
			{ID: "second", Name: "Body", ReuseImageFrom: "first", VideoPrompt: "Synthetic video prompt"},
			{ID: "third", Name: "CTA", ReuseImageFrom: "first", VideoPrompt: "Synthetic video prompt"},
		}}})
	}
	if created["isError"] == true {
		t.Fatal(created)
	}
	rpc.callTool("flashflow_approve", map[string]any{"number": productionID, "userAuthorized": true})
	records, err := batches.NewDispatchStore(database).ListOpenForClient(ctx, receipt.ClientID)
	if err != nil || len(records) != 1 {
		t.Fatal(records, err)
	}
	batchID, _ := batches.StableImportID([]string{"flow-dispatch-v1", receipt.ClientID, records[0].Command.Manifest.ID})
	// A previously confirmed project is preloaded. The home creation UI has separate browser coverage.
	if _, err := database.Exec(`INSERT INTO flow_batches(id,client_id,name,mode,status,project_id,revision,created_at,updated_at) VALUES(?,?,'fixture','new-project','ready',?,1,1,1)`, batchID, receipt.ClientID, project); err != nil {
		t.Fatal(err)
	}
	runtime := flowexec.NewRuntime(func() (browser.Config, error) { return cfg, nil }, srv.BaseURL)
	defer runtime.Close()
	if _, err := runtime.Start(ctx); err != nil {
		t.Fatal(err)
	}
	rpc.callTool("flashflow_queue_control", map[string]any{"action": "resume", "clientId": receipt.ClientID, "userAuthorized": true})
	for {
		result := rpc.callTool("flashflow_wait_order", map[string]any{"order": productionID, "waitSeconds": 30})
		var snapshot orders.OrderMonitorSnapshot
		if err := json.Unmarshal([]byte(result["content"].([]any)[0].(map[string]any)["text"].(string)), &snapshot); err != nil {
			t.Fatal(err)
		}
		if snapshot.Status == "completed" {
			if len(snapshot.Files) != expected || snapshot.ExpectedDownloads != expected {
				t.Fatal(snapshot)
			}
			for _, file := range snapshot.Files {
				if info, err := os.Stat(file.FilePath); err != nil || info.Size() != file.FileSize {
					t.Fatal(file, err)
				}
			}
			break
		}
		if snapshot.Status != "in_progress" {
			t.Fatal("production stopped", snapshot)
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
	}
	rpc.callTool("flashflow_list_videos", map[string]any{})
	rpc.callTool("flashflow_approve", map[string]any{"number": productionID, "userAuthorized": true})
	runtime.Close()
	if err := srv.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	restarted, err := server.New(ctx, configuration)
	if err != nil {
		t.Fatal(err)
	}
	if err := restarted.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer restarted.Shutdown(context.Background())
	client, err := NewAgentClient(restarted.BaseURL())
	if err != nil {
		t.Fatal(err)
	}
	var videos []map[string]any
	if err := client.GetJSON(ctx, "/manage/videos", &videos); err != nil || len(videos) != expected {
		t.Fatal("restart lost outputs", videos, err)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM queue_tasks").Scan(&count); err != nil || count != expected {
		t.Fatal("restart duplicated tasks", count, err)
	}

}
