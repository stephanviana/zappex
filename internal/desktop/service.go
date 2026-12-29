package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"zappex/internal/browser"
	"zappex/internal/creativerules"
	"zappex/internal/db"
	"zappex/internal/flowexec"
	"zappex/internal/library"
	"zappex/internal/materials"
	"zappex/internal/orders"
	"zappex/internal/paths"
	"zappex/internal/server"
)

type Service struct {
	paths  paths.DesktopPaths
	flow   *flowexec.Runtime
	srvMu  sync.Mutex
	srv    *server.Server
	apiErr string
}

type EnvironmentInfo struct {
	RootDir          string               `json:"rootDir"`
	DatabasePath     string               `json:"databasePath"`
	MaterialsDir     string               `json:"materialsDir"`
	LibraryDir       string               `json:"libraryDir"`
	VideosDir        string               `json:"videosDir"`
	AgentWorkspace   string               `json:"agentWorkspace"`
	ImageModels      []orders.ModelOption `json:"imageModels"`
	VideoModels      []orders.ModelOption `json:"videoModels"`
	CloneModes       []orders.ModelOption `json:"cloneModes"`
	DefaultImage     string               `json:"defaultImageModel"`
	DefaultVideo     string               `json:"defaultVideoModel"`
	DefaultCloneMode string               `json:"defaultCloneMode"`
}

type FormatsSnapshot struct {
	Origins map[string]creativerules.FormatOrigin `json:"origins,omitempty"`
	Hash    string                                `json:"hash"`
	Formats []library.CatalogueEntry              `json:"formats"`
	Status  library.Status                        `json:"status"`
}

type CleanupSnapshot struct {
	Materials []materials.Material `json:"materials"`
	Bytes     int64                `json:"bytes"`
}

func New() (*Service, error) {
	resolved, err := paths.Resolve()
	if err != nil {
		return nil, err
	}
	service := &Service{paths: resolved}
	service.flow = flowexec.NewRuntime(browser.LoadConfig, func() string {
		service.srvMu.Lock()
		defer service.srvMu.Unlock()
		if service.srv != nil {
			return service.srv.BaseURL()
		}
		return "http://127.0.0.1:4319"
	})
	return service, nil
}

func (s *Service) DatabasePath() string { return s.paths.DatabasePath }
func (s *Service) MaterialsDir() string { return s.paths.MaterialsDir }

func (s *Service) Environment() EnvironmentInfo {
	return EnvironmentInfo{
		RootDir:          s.paths.RootDir,
		DatabasePath:     s.paths.DatabasePath,
		MaterialsDir:     s.paths.MaterialsDir,
		LibraryDir:       s.paths.LibraryDir,
		VideosDir:        s.paths.VideosDir,
		AgentWorkspace:   agentWorkspace(),
		ImageModels:      orders.ImageModels,
		VideoModels:      orders.VideoModels,
		CloneModes:       orders.CloneModes,
		DefaultImage:     orders.DefaultImageModel,
		DefaultVideo:     orders.DefaultOrderVideoModel,
		DefaultCloneMode: orders.DefaultCloneMode,
	}
}

func (s *Service) ListOrders() (orders.Snapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return orders.List(ctx, s.paths.DatabasePath)
}

func (s *Service) GetOrder(idOrNumber string) (orders.Summary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return orders.Get(ctx, s.paths.DatabasePath, idOrNumber)
}

func (s *Service) CreateOrder(draft orders.OrderDraft) (orders.Summary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	catalogue, err := creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).OrderFormats()
	draft.PreparationMode = orders.FlexiblePreparation
	if err != nil {
		return orders.Summary{}, err
	}
	return orders.Create(ctx, s.paths.DatabasePath, draft, catalogue)
}

func (s *Service) ClearOrders(ids []string) (orders.ClearResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return orders.Clear(ctx, s.paths.DatabasePath, ids)
}

func (s *Service) CancelOrder(id string) (orders.Summary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return orders.Cancel(ctx, s.paths.DatabasePath, id)
}

func (s *Service) ListFormats() (FormatsSnapshot, error) {
	catalog, err := creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).Catalog()
	if err != nil {
		return FormatsSnapshot{}, err
	}
	status, err := catalog.Status()
	if err != nil {
		return FormatsSnapshot{}, err
	}
	hash := status.DraftHash
	catalogue, err := catalog.Entries()
	if err != nil {
		problem := err.Error()
		status.Problem = &problem
		return FormatsSnapshot{Hash: hash, Formats: []library.CatalogueEntry{}, Status: status}, nil
	}
	origins, err := creativerules.FormatOrigins(s.paths.LibraryDir, s.paths.DatabasePath)
	if err != nil {
		return FormatsSnapshot{}, err
	}
	return FormatsSnapshot{Hash: hash, Formats: catalogue, Status: status, Origins: origins}, nil
}

func (s *Service) LibraryStatus() (library.Status, error) {
	snapshot, err := s.ListFormats()
	return snapshot.Status, err
}

func (s *Service) CleanupCandidates() (CleanupSnapshot, error) {
	if _, err := os.Stat(s.paths.DatabasePath); os.IsNotExist(err) {
		return CleanupSnapshot{Materials: []materials.Material{}}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	database, err := db.OpenReadOnly(s.paths.DatabasePath)
	if err != nil {
		return CleanupSnapshot{}, err
	}
	defer database.Close()
	list, err := materials.Candidates(ctx, database, time.Now().UnixMilli())
	if err != nil {
		return CleanupSnapshot{}, err
	}
	var bytesTotal int64
	for _, m := range list {
		bytesTotal += m.Size
	}
	return CleanupSnapshot{Materials: list, Bytes: bytesTotal}, nil
}

func (s *Service) CleanupMaterials(ids []string) (materials.CleanupResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, s.paths.DatabasePath)
	if err != nil {
		return materials.CleanupResult{}, err
	}
	defer database.Close()
	return materials.Cleanup(ctx, database, s.paths.MaterialsDir, ids)
}

func (s *Service) OpenFolder(target string) error {
	var folder string
	switch target {
	case "library":
		folder = s.paths.LibraryDir
	case "videos":
		folder = s.paths.VideosDir
	case "workspace":
		folder = agentWorkspace()
	default:
		return fmt.Errorf("pasta desconhecida: %s", target)
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return fmt.Errorf("não foi possível acessar a pasta local")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", folder)
	case "darwin":
		cmd = exec.Command("open", folder)
	default:
		cmd = exec.Command("xdg-open", folder)
	}
	return cmd.Start()
}
