package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"zappex/internal/browser"
	"zappex/internal/creativerules"
	"zappex/internal/db"
)

type DiagnosticCheck struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	State   string `json:"state"`
	Summary string `json:"summary"`
	Detail  string `json:"detail"`
	Action  string `json:"action,omitempty"`
}
type DiagnosticReport struct {
	CheckedAt int64             `json:"checkedAt"`
	Platform  string            `json:"platform"`
	Checks    []DiagnosticCheck `json:"checks"`
}

func (s *Service) Diagnostics() (DiagnosticReport, error) {
	report := DiagnosticReport{CheckedAt: time.Now().UnixMilli(), Platform: runtime.GOOS + "/" + runtime.GOARCH, Checks: []DiagnosticCheck{}}
	add := func(id, label, state, summary, detail, action string) {
		report.Checks = append(report.Checks, DiagnosticCheck{id, label, state, summary, detail, action})
	}
	cfg, err := browser.LoadConfig()
	if err != nil {
		add("chrome", "Google Chrome", "error", "Configuração indisponível", "Confira o navegador em Configurações.", "settings")
	} else if _, err := browser.ChromeExecutable(cfg); err != nil {
		add("chrome", "Google Chrome", "warning", "Chrome não encontrado", "Instale o Google Chrome ou selecione o executável em Configurações.", "settings")
	} else {
		add("chrome", "Google Chrome", "ok", "Executável encontrado", "O diagnóstico não abre o navegador.", "")
	}
	if runtime.GOOS == "windows" {
		version := ""
		if app := application.Get(); app != nil {
			version, _ = app.Env.Info().PlatformInfo["WebView2"].(string)
		}
		if version == "" {
			add("webview", "WebView2", "warning", "Versão não identificada", "Confira a instalação do Microsoft Edge WebView2 Runtime.", "")
		} else {
			add("webview", "WebView2", "ok", "Runtime disponível", version, "")
		}
	} else {
		add("webview", "Interface desktop", "info", "Plataforma "+runtime.GOOS, "A verificação de WebView2 aplica-se ao Windows.", "")
	}
	connections, err := s.ConnectionStatus()
	if err != nil || !connections.APIListening {
		add("api", "Serviço local", "warning", "Serviço indisponível", "Confira se outra instância ocupa a porta local e reabra o aplicativo.", "connections")
	} else {
		add("api", "Serviço local", "ok", "API ativa", "O servidor atende somente conexões locais.", "")
	}
	if len(connections.Agents) > 0 {
		add("agent", "Agente de IA", "ok", "Agente conectado", fmt.Sprintf("%d sessão(ões) MCP ativa(s).", len(connections.Agents)), "")
	} else {
		add("agent", "Agente de IA", "warning", "Nenhum agente conectado", "Conecte seu agente em Conexões para preparar os pedidos.", "connections")
	}
	connected := false
	for _, client := range connections.Clients {
		if client.Connected && client.RevokedAt == nil {
			connected = true
		}
	}
	if connected {
		add("executor", "Executor do Flow", "ok", "Executor conectado", "A pausa da fila permanece sob seu controle.", "")
	} else {
		add("executor", "Executor do Flow", "info", "Executor desconectado", "Faça login no Chrome, feche a janela de login e use Conectar Flow.", "connections")
	}
	if s.flow != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		session, err := s.flow.ReadSession(ctx)
		cancel()
		switch {
		case err != nil:
			add("flow-session", "Sessão do Flow", "warning", "Não foi possível consultar", "Consulte a sessão em Conexões e confira o Chrome dedicado.", "connections")
		case session.State == "ready" || session.State == "busy":
			add("flow-session", "Sessão do Flow", "ok", "Sessão autenticada", "Consulta de estado concluída sem iniciar produção.", "")
		default:
			add("flow-session", "Sessão do Flow", "info", "Login ou conexão pendente", "Use Abrir login e conclua a autenticação antes de conectar o executor.", "connections")
		}
	} else {
		add("flow-session", "Sessão do Flow", "info", "Sessão não consultada", "Abra Conexões para consultar a sessão.", "connections")
	}
	catalog, err := creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath).Catalog()
	if err != nil {
		add("library", "Biblioteca criativa", "error", "Biblioteca indisponível", "Abra a Biblioteca para conferir as regras ou instalar um pacote válido.", "library")
	} else {
		status, err := catalog.Status()
		if err != nil || !status.Configured {
			add("library", "Biblioteca criativa", "warning", "Regras incompletas", "Configure uma base e pelo menos um formato válido na Biblioteca.", "library")
		} else if status.Problem != nil {
			add("library", "Biblioteca criativa", "warning", "Há formatos que precisam de revisão", "Os formatos válidos continuam disponíveis. Consulte os avisos da Biblioteca.", "library")
		} else {
			entries, _ := catalog.Entries()
			add("library", "Biblioteca criativa", "ok", fmt.Sprintf("%d formatos disponíveis", len(entries)), "Regras e formatos foram lidos sem alterações.", "")
		}
	}
	pkg, err := s.CreativeRulesPackage()
	if err != nil {
		add("rules-package", "Pacote Creative Rules", "warning", "Pacote não passou na conferência", "Selecione um ZIP válido na Biblioteca para instalar ou atualizar as regras oficiais.", "library")
	} else if !pkg.Available {
		add("rules-package", "Pacote Creative Rules", "info", "Pacote oficial não instalado", "Você pode instalar um pacote na Biblioteca ou utilizar somente formatos pessoais.", "library")
	} else {
		add("rules-package", "Pacote Creative Rules", "ok", pkg.Version, fmt.Sprintf("%d formatos oficiais conferidos.", pkg.FormatCount), "")
	}
	report.Checks = append(report.Checks, storageCheck("storage-data", "Armazenamento do aplicativo", s.paths.RootDir), storageCheck("storage-downloads", "Armazenamento dos vídeos", s.paths.DownloadsDir), databaseCheck(s.paths.DatabasePath))
	executable, err := os.Executable()
	if err == nil {
		report.Checks = append(report.Checks, installationCheck(filepath.Dir(executable)))
	}
	return report, nil
}

func storageCheck(id, label, path string) DiagnosticCheck {
	check := DiagnosticCheck{ID: id, Label: label, State: "warning", Summary: "Não foi possível consultar o espaço", Detail: "Confira a disponibilidade da unidade de armazenamento.", Action: "settings"}
	for path != "" {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			break
		}
		parent := filepath.Dir(path)
		if parent == path {
			return check
		}
		path = parent
	}
	if path == "" {
		return check
	}
	available, err := diskAvailable(path)
	if err != nil {
		return check
	}
	check.Summary = fmt.Sprintf("%.1f GB disponíveis", float64(available)/(1024*1024*1024))
	check.State = "ok"
	check.Detail = "Consulta de espaço livre concluída sem criar arquivos."
	check.Action = ""
	if available < 1024*1024*1024 {
		check.State = "warning"
		check.Detail = "Há pouco espaço livre. Libere espaço antes de iniciar uma produção."
		check.Action = "settings"
	}
	return check
}

func databaseCheck(path string) DiagnosticCheck {
	check := DiagnosticCheck{ID: "database", Label: "Banco de dados", State: "info", Summary: "Banco ainda não inicializado", Detail: "A leitura do diagnóstico não inicializa dados."}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return check
	}
	check.State = "warning"
	check.Summary = "Não foi possível verificar o banco"
	check.Detail = "Preserve os dados existentes e confira o armazenamento antes de continuar."
	database, err := db.OpenReadOnly(path)
	if err != nil {
		return check
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var result string
	if err = database.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err == nil && result == "ok" {
		check.State = "ok"
		check.Summary = "Verificação concluída"
		check.Detail = "A estrutura do banco passou na verificação de consistência."
	}
	return check
}
