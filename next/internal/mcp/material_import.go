package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"flow-batch-automator/desktop/internal/materials"
)

func (c *AgentClient) importMaterial(ctx context.Context, path string) (any, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("Informe o caminho absoluto do material no computador do conector MCP.")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > materials.VideoMaterialLimit {
		return nil, errors.New("Use um arquivo regular de até 64 MB.")
	}
	cookie, err := c.EnsureSession(ctx)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/manage/materials", io.LimitReader(file, materials.VideoMaterialLimit+1))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Cookie", cookie)
	request.Header.Set("Origin", c.baseURL)
	request.Header.Set("X-Flow-Management", "1")
	request.Header.Set("x-flow-filename", filepath.Base(path))
	response, err := c.httpC.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var out any
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if response.StatusCode != 200 {
		return nil, errors.New("O aplicativo recusou o material. Confira tipo, tamanho e sessão.")
	}
	return out, nil
}
