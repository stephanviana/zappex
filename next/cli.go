package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	creativerules "flow-batch-automator/desktop/creative-rules"
	"flow-batch-automator/desktop/internal/librarycli"
	"flow-batch-automator/desktop/internal/mcp"
	"flow-batch-automator/desktop/internal/mcpinstall"
)

func hasCLIMode(args []string) bool {
	for _, raw := range args {
		switch {
		case raw == "--mcp" || raw == "-mcp" || strings.HasPrefix(raw, "--mcp=") || strings.HasPrefix(raw, "-mcp="):
			return true
		case raw == "--install" || raw == "-install" || strings.HasPrefix(raw, "--install=") || strings.HasPrefix(raw, "-install="):
			return true
		case raw == "--library" || raw == "-library" || strings.HasPrefix(raw, "--library=") || strings.HasPrefix(raw, "-library="):
			return true
		case raw == "--seed" || raw == "-seed" || strings.HasPrefix(raw, "--seed=") || strings.HasPrefix(raw, "-seed="):
			return true
		}
	}
	return false
}

func runCLI(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, executablePath string) (bool, error) {
	if !hasCLIMode(args) {
		return false, nil
	}

	fs := flag.NewFlagSet("flashflow", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var mcpMode bool
	var installClient string
	var configFile string
	var workspace string
	var serverURL string
	var codexHome string
	var offline librarycli.Options
	var seedDir string

	fs.BoolVar(&mcpMode, "mcp", false, "Executa o servidor MCP FlashFlow por stdio")
	fs.StringVar(&installClient, "install", "", "Instala o conector MCP FlashFlow em antigravity ou codex")
	fs.StringVar(&configFile, "config", "", "Caminho explícito do arquivo de configuração MCP")
	fs.StringVar(&workspace, "workspace", "", "Pasta de trabalho de checkout para pedidos")
	fs.StringVar(&serverURL, "server", "", "URL HTTP local da aplicação (padrão http://127.0.0.1:4319)")
	fs.StringVar(&codexHome, "codex-home", "", "Diretório CODEX_HOME alternativo")
	fs.StringVar(&seedDir, "seed", "", "Inicializa uma pasta vazia ou modular sem capturas com creative-rules")

	fs.StringVar(&offline.Action, "library", "", "Manutenção offline da biblioteca")
	fs.StringVar(&offline.Directory, "directory", "", "Pasta da biblioteca")
	fs.StringVar(&offline.File, "file", "", "Arquivo de origem ou destino")
	fs.StringVar(&offline.Revision, "revision", "", "Revisão a restaurar")
	fs.StringVar(&offline.ExpectedHash, "expected-hash", "", "Hash do rascunho lido antes da alteração")
	fs.BoolVar(&offline.ArchiveAuthorized, "archive-authorized", false, "Autoriza arquivar o rascunho antes de importar ou restaurar")
	if err := fs.Parse(args); err != nil {
		return true, err
	}
	modes := 0
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "mcp", "install", "seed", "library":
			modes++
		}
	})
	if modes != 1 || fs.NArg() != 0 {
		return true, errors.New("escolha somente um modo entre --mcp, --install, --seed e --library, sem argumentos extras")
	}

	if offline.Action != "" {
		result, err := librarycli.Run(offline)
		if err != nil {
			return true, err
		}
		return true, json.NewEncoder(stdout).Encode(result)
	}
	if seedDir != "" {
		seeded, err := creativerules.Seed(seedDir)
		if err != nil {
			return true, err
		}
		enc, _ := json.MarshalIndent(map[string]any{"seeded": seeded, "dir": seedDir}, "", "  ")
		_, _ = fmt.Fprintln(stdout, string(enc))
		return true, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return true, fmt.Errorf("erro ao resolver diretório do usuário: %w", err)
	}

	if installClient != "" {
		res, err := mcpinstall.Install(mcpinstall.Options{
			Client:      installClient,
			CodexHome:   codexHome,
			HomeDir:     home,
			ConfigFile:  configFile,
			Workspace:   workspace,
			ServerURL:   serverURL,
			CommandPath: executablePath,
		})
		if err != nil {
			return true, err
		}
		enc, _ := json.MarshalIndent(res, "", "  ")
		_, _ = fmt.Fprintln(stdout, string(enc))
		return true, nil
	}

	if !mcpMode {
		return true, errors.New("informe --mcp, --install ou --seed")
	}

	apiURL := os.Getenv("FLASHFLOW_API_URL")
	if serverURL != "" {
		apiURL = serverURL
	}
	if apiURL == "" {
		apiURL = "http://127.0.0.1:4319"
	}
	wsDir := os.Getenv("FLASHFLOW_AGENT_WORKSPACE")
	if workspace != "" {
		wsDir = workspace
	}
	if wsDir == "" {
		wsDir = filepath.Join(home, ".flashflow", "pedidos")
	}

	srv, err := mcp.NewFlashFlowServer(apiURL, wsDir)
	if err != nil {
		return true, fmt.Errorf("erro ao iniciar MCP: %w", err)
	}
	if err := srv.Serve(ctx, stdin, stdout); err != nil && ctx.Err() == nil {
		return true, fmt.Errorf("erro no transporte MCP stdio: %w", err)
	}
	return true, nil
}
