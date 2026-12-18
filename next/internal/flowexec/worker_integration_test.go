package flowexec_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/flowexec"
	"flow-batch-automator/desktop/internal/paths"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/server"
)

func TestNativeWorkerPairingPauseAndRevocation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	root := t.TempDir()
	srv, err := server.New(ctx, server.Config{Addr: "127.0.0.1:0", Paths: paths.DesktopPaths{RootDir: root, DatabasePath: filepath.Join(root, "app.sqlite"), LibraryDir: filepath.Join(root, "library"), MaterialsDir: filepath.Join(root, "materials"), DownloadsDir: root, VideosDir: filepath.Join(root, "Flow", "Videos")}})
	if err != nil {
		t.Fatal(err)
	}
	if err = srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer srv.Shutdown(context.Background())
	cfg := browser.Config{Home: filepath.Join(root, "browser"), Profile: filepath.Join(root, "profile")}
	runtime := flowexec.NewRuntime(func() (browser.Config, error) { return cfg, nil }, srv.BaseURL)
	defer runtime.Close()
	if _, err = runtime.Start(ctx); err == nil {
		t.Fatal("unpaired worker connected")
	}
	api, err := flowexec.OpenExecutorAPI(cfg.Home, srv.BaseURL())
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := api.Pair(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = runtime.Start(ctx); err == nil {
		t.Fatal("unconfirmed worker connected")
	}
	if _, err = srv.ClientStore().ApprovePairing(ctx, receipt.RequestID, receipt.Code, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	database, err := db.OpenReadWrite(ctx, filepath.Join(root, "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err = queue.NewQueueMutations(queue.NewQueueDatabase(database)).Control(ctx, receipt.ClientID, "pause", true); err != nil {
		t.Fatal(err)
	}
	status, err := runtime.Start(ctx)
	if err != nil || !status.Running {
		t.Fatalf("worker handshake: %#v %v", status, err)
	}
	var snapshot queue.QueueSnapshot
	if err = api.CallSigned(ctx, "GET", "/api/queue", nil, &snapshot); err != nil || !snapshot.OperatorPaused {
		t.Fatalf("worker resumed persisted pause: %#v %v", snapshot, err)
	}
	if err = srv.ClientStore().RevokeClient(ctx, receipt.ClientID, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	srv.Hub().RevokeClient(receipt.ClientID)
	for runtime.WorkerStatus().Running && ctx.Err() == nil {
		time.Sleep(20 * time.Millisecond)
	}
	if runtime.WorkerStatus().Running || runtime.WorkerStatus().Error == "" {
		t.Fatal("revocation did not stop worker with a diagnosis")
	}
	if _, err = runtime.Start(ctx); err == nil {
		t.Fatal("revoked worker reconnected")
	}
	release, err := browser.AcquireWorkerLock(cfg.Home)
	if err != nil {
		t.Fatal("worker lock not released", err)
	}
	release()
}
