package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"flow-batch-automator/desktop/internal/queue"
)

type Video struct {
	ID          string `json:"id"`
	Product     string `json:"product"`
	Video       string `json:"video"`
	Take        string `json:"take"`
	Model       string `json:"model"`
	Aspect      string `json:"aspect"`
	Prompt      string `json:"prompt"`
	Copy        string `json:"copy"`
	Attempt     int    `json:"attempt"`
	CreatedAt   int64  `json:"createdAt"`
	FilePath    string `json:"filePath"`
	FileSize    int64  `json:"fileSize"`
	FileStatus  string `json:"fileStatus"`
	Replacement bool   `json:"replacement"`
}

func List(ctx context.Context, database *sql.DB) ([]Video, error) {
	rows, err := database.QueryContext(ctx, `SELECT q.id,q.input,q.result,q.attempt_count,q.updated_at,
 EXISTS(SELECT 1 FROM queue_task_substitutions s WHERE s.original_task_id=q.id)
 FROM queue_current_tasks q WHERE q.state='completed' AND q.result IS NOT NULL ORDER BY q.updated_at DESC,q.sequence DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	videos := []Video{}
	for rows.Next() {
		var v Video
		var inputRaw, resultRaw string
		if err := rows.Scan(&v.ID, &inputRaw, &resultRaw, &v.Attempt, &v.CreatedAt, &v.Replacement); err != nil {
			return nil, err
		}
		var input queue.TaskInput
		var result queue.QueueResult
		if err := json.Unmarshal([]byte(inputRaw), &input); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(resultRaw), &result); err != nil {
			return nil, err
		}
		if result.FilePath == "" {
			continue
		}
		v.Product, v.Video, v.Take = input.Product, input.Video, input.Take
		v.Prompt, v.Copy = input.Original.VideoPrompt, input.Original.Copy
		if input.Flow != nil {
			v.Model, v.Aspect = input.Flow.VideoModel, input.Flow.Aspect
		}
		v.FilePath, v.FileSize = result.FilePath, result.FileSize
		v.FileStatus = "missing"
		if info, err := os.Stat(v.FilePath); err == nil && info.Mode().IsRegular() {
			v.FileStatus = "available"
			if info.Size() != v.FileSize {
				v.FileStatus = "changed"
			}
		}
		videos = append(videos, v)
	}
	return videos, rows.Err()
}

// Only a registered, available MP4 can select a folder. The caller never supplies a path.
func Folder(ctx context.Context, database *sql.DB, id string) (string, error) {
	var raw string
	if err := database.QueryRowContext(ctx, "SELECT result FROM queue_current_tasks WHERE id=? AND state='completed'", id).Scan(&raw); err != nil {
		return "", err
	}
	var result queue.QueueResult
	if json.Unmarshal([]byte(raw), &result) != nil || filepath.Ext(result.FilePath) != ".mp4" || !filepath.IsAbs(result.FilePath) {
		return "", errors.New("Destino do vídeo indisponível neste sistema.")
	}
	info, err := os.Stat(result.FilePath)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("O vídeo foi movido ou não está disponível.")
	}
	return filepath.Dir(result.FilePath), nil
}
