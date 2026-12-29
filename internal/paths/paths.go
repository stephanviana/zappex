package paths

import (
	"fmt"
	"os"
	"path/filepath"

	"zappex/internal/appenv"
)

type DesktopPaths struct {
	RootDir      string
	DatabasePath string
	MaterialsDir string
	LibraryDir   string
	DownloadsDir string
	VideosDir    string
}

func Resolve() (DesktopPaths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return DesktopPaths{}, fmt.Errorf("pasta do usuário indisponível")
	}
	rootDir := appenv.Get("ZAPPEX_HOME")
	if rootDir == "" {
		rootDir = filepath.Join(home, ".flashflow")
	}
	rootAbs, err := filepath.Abs(rootDir)
	if err != nil {
		return DesktopPaths{}, fmt.Errorf("pasta do aplicativo inválida")
	}

	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = filepath.Join(rootAbs, "data", "flashflow.sqlite")
	}
	dbAbs, err := filepath.Abs(dbPath)
	if err != nil {
		return DesktopPaths{}, fmt.Errorf("caminho do banco inválido")
	}

	materialsDir := os.Getenv("MATERIALS_DIR")
	if materialsDir == "" {
		materialsDir = filepath.Join(rootAbs, "data", "materials")
	}
	materialsAbs, err := filepath.Abs(materialsDir)
	if err != nil {
		return DesktopPaths{}, fmt.Errorf("pasta de materiais inválida")
	}

	libraryDir := appenv.Get("ZAPPEX_LIBRARY_DIR")
	if libraryDir == "" {
		libraryDir = os.Getenv("LIBRARY_DIR")
	}
	if libraryDir == "" {
		libraryDir = filepath.Join(rootAbs, "biblioteca")
	}
	libraryAbs, err := filepath.Abs(libraryDir)
	if err != nil {
		return DesktopPaths{}, fmt.Errorf("pasta da biblioteca inválida")
	}

	downloadsDir := appenv.Get("ZAPPEX_DOWNLOADS_DIR")
	if downloadsDir == "" {
		downloadsDir = filepath.Join(home, "Downloads")
	}
	downloadsAbs, err := filepath.Abs(downloadsDir)
	if err != nil {
		return DesktopPaths{}, fmt.Errorf("pasta de downloads inválida")
	}

	return DesktopPaths{
		RootDir:      rootAbs,
		DatabasePath: dbAbs,
		MaterialsDir: materialsAbs,
		LibraryDir:   libraryAbs,
		DownloadsDir: downloadsAbs,
		VideosDir:    filepath.Join(downloadsAbs, "Flow", "Videos"),
	}, nil
}
