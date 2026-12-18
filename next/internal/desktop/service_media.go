package desktop

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"

	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/media"
)

func (s *Service) ListVideos() ([]media.Video, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := os.Stat(s.paths.DatabasePath); os.IsNotExist(err) {
		return []media.Video{}, nil
	}
	database, err := db.OpenReadOnly(s.paths.DatabasePath)
	if err != nil {
		return nil, err
	}
	defer database.Close()
	return media.List(ctx, database)
}

func (s *Service) OpenVideoFolder(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadOnly(s.paths.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	folder, err := media.Folder(ctx, database, id)
	if err != nil {
		return err
	}
	return openLocalFolder(folder)
}

func openLocalFolder(folder string) error {
	command := "xdg-open"
	if runtime.GOOS == "windows" {
		command = "explorer.exe"
	}
	if runtime.GOOS == "darwin" {
		command = "open"
	}
	return exec.Command(command, folder).Run()
}
