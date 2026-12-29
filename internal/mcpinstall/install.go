package mcpinstall

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"zappex/internal/appenv"
)

// ClientAntigravity targets Google Antigravity IDE MCP configuration.
const ClientAntigravity = "antigravity"

// ClientCodex targets OpenAI Codex CLI TOML MCP configuration.
const ClientCodex = "codex"

// Options configures installing the integrated Zappex MCP entry (--mcp).
type Options struct {
	BackupAuthorized bool   `json:"backupAuthorized,omitempty"`
	Client           string `json:"client"`
	CodexHome        string `json:"codexHome,omitempty"`
	HomeDir          string `json:"homeDir,omitempty"`
	ConfigFile       string `json:"configFile,omitempty"`
	Workspace        string `json:"workspace,omitempty"`
	ServerURL        string `json:"server,omitempty"`
	CommandPath      string `json:"commandPath,omitempty"`
}

// Result reports written paths and backup location after installation.
type Result struct {
	Client      string `json:"client"`
	ConfigFile  string `json:"configFile"`
	CommandPath string `json:"commandPath"`
	Workspace   string `json:"workspace"`
	Server      string `json:"server"`
	BackupFile  string `json:"backupFile,omitempty"`
	Updated     bool   `json:"updated"`
}

// ValidateLocalServerURL ensures MCP server URLs target loopback HTTP only.
func ValidateLocalServerURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", errors.New("Informe uma URL HTTP local válida para o servidor.")
	}
	host := u.Hostname()
	if u.Scheme != "http" || (host != "127.0.0.1" && host != "localhost") ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("O servidor deve usar HTTP local (127.0.0.1 ou localhost), sem credenciais ou caminho adicional.")
	}
	if u.Port() == "" {
		return u.Scheme + "://" + host, nil
	}
	return u.Scheme + "://" + u.Host, nil
}

// DefaultConfigFile computes the target config path for Antigravity or Codex.
func DefaultConfigFile(client, homeDir, codexHome string) string {
	if client == ClientCodex {
		base := codexHome
		if base == "" {
			base = filepath.Join(homeDir, ".codex")
		}
		return filepath.Join(base, "config.toml")
	}
	return filepath.Join(homeDir, ".gemini", "config", "mcp_config.json")
}

// Install creates or updates MCP configuration atomically with backup preservation.
func Install(opts Options) (Result, error) {
	client := opts.Client
	if client == "" {
		client = ClientAntigravity
	}
	if client != ClientAntigravity && client != ClientCodex {
		return Result{}, fmt.Errorf("cliente MCP não suportado: %s", client)
	}
	home := opts.HomeDir
	if home == "" {
		resolved, err := os.UserHomeDir()
		if err != nil {
			return Result{}, err
		}
		home = resolved
	}
	cfgFile := opts.ConfigFile
	if cfgFile == "" {
		codexHome := opts.CodexHome
		if codexHome == "" {
			codexHome = os.Getenv("CODEX_HOME")
		}
		cfgFile = DefaultConfigFile(client, home, codexHome)
	}
	cfgFile = filepath.Clean(cfgFile)

	commandPath, err := persistentExecutable(opts.CommandPath)
	if err != nil {
		return Result{}, err
	}

	original, err := readRegularFile(cfgFile)
	if err != nil {
		return Result{}, err
	}

	codex := client == ClientCodex
	root, err := parseConfigMap(original, codex)
	if err != nil {
		return Result{}, err
	}

	serverKey := "mcpServers"
	if codex {
		serverKey = "mcp_servers"
	}
	servers, err := ensureSubMap(root, serverKey, codex)
	if err != nil {
		return Result{}, err
	}
	if !codex {
		if err := unwrapNestedMcpServers(servers); err != nil {
			return Result{}, err
		}
	}

	prevBatch, err := existingServerMap(servers, "zappex")
	if err != nil {
		return Result{}, err
	}
	prevEnv, err := readEnvMap(prevBatch, "zappex.env")
	if err != nil {
		return Result{}, err
	}

	workspace := opts.Workspace
	if workspace == "" {
		if w := appenv.FromMap(prevEnv, "ZAPPEX_AGENT_WORKSPACE"); w != "" {
			workspace = w
		} else {
			workspace = filepath.Join(appenv.DataHome(home), "pedidos")
		}
	}
	absWorkspace, err := filepath.Abs(workspace)
	if err != nil {
		return Result{}, err
	}

	serverURL := opts.ServerURL
	if serverURL == "" {
		if s := appenv.FromMap(prevEnv, "ZAPPEX_API_URL"); s != "" {
			serverURL = s
		} else {
			serverURL = "http://127.0.0.1:4319"
		}
	}
	normalizedServer, err := ValidateLocalServerURL(serverURL)
	if err != nil {
		return Result{}, err
	}

	nextEnv := cloneStringMap(prevEnv)
	if err := applyBrowserEnvironment(nextEnv); err != nil {
		return Result{}, err
	}
	nextEnv["ZAPPEX_API_URL"] = normalizedServer
	nextEnv["ZAPPEX_AGENT_WORKSPACE"] = absWorkspace

	batchEntry := cloneAnyMap(prevBatch)
	batchEntry["command"] = commandPath
	batchEntry["args"] = []string{"--mcp"}
	batchEntry["env"] = nextEnv
	servers["zappex"] = batchEntry

	root[serverKey] = servers
	serialized, err := serializeConfigMap(root, codex)
	if err != nil {
		return Result{}, err
	}

	if original != nil && bytes.Equal(original, serialized) {
		return Result{
			Client:      client,
			ConfigFile:  cfgFile,
			CommandPath: commandPath,
			Workspace:   absWorkspace,
			Server:      normalizedServer,
			Updated:     false,
		}, nil
	}

	var backupPath string
	if original != nil && opts.BackupAuthorized {
		backupPath, err = createBackup(cfgFile, original)
		if err != nil {
			return Result{}, err
		}
	}
	if err := atomicReplace(cfgFile, serialized, original); err != nil {
		return Result{}, err
	}
	return Result{
		Client:      client,
		ConfigFile:  cfgFile,
		CommandPath: commandPath,
		Workspace:   absWorkspace,
		Server:      normalizedServer,
		BackupFile:  backupPath,
		Updated:     true,
	}, nil
}

func parseConfigMap(raw []byte, codex bool) (map[string]any, error) {
	if raw == nil {
		return map[string]any{}, nil
	}
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if strings.TrimSpace(string(trimmed)) == "" {
		return map[string]any{}, nil
	}
	var out map[string]any
	if codex {
		if _, err := toml.Decode(string(trimmed), &out); err != nil {
			return nil, errors.New("A configuração MCP contém TOML inválido. O arquivo original foi preservado.")
		}
	} else {
		if err := json.Unmarshal(trimmed, &out); err != nil {
			return nil, errors.New("A configuração MCP contém JSON inválido. O arquivo original foi preservado.")
		}
	}
	if out == nil {
		return nil, errors.New("Configuração inválida na raiz. O arquivo original foi preservado.")
	}
	return out, nil
}

func serializeConfigMap(root map[string]any, codex bool) ([]byte, error) {
	if codex {
		var buf bytes.Buffer
		enc := toml.NewEncoder(&buf)
		if err := enc.Encode(root); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func ensureSubMap(root map[string]any, key string, _ bool) (map[string]any, error) {
	val, exists := root[key]
	if !exists || val == nil {
		return map[string]any{}, nil
	}
	m, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("Configuração inválida em %s. O arquivo original foi preservado.", key)
	}
	return m, nil
}

func unwrapNestedMcpServers(servers map[string]any) error {
	nestedRaw, hasNested := servers["mcpServers"]
	if !hasNested {
		return nil
	}
	nested, ok := nestedRaw.(map[string]any)
	if ok && len(nested) == 1 {
		for _, name := range []string{"zappex", "flashflow"} {
			if nested[name] != nil && servers[name] == nil {
				servers[name] = nested[name]
				delete(servers, "mcpServers")
				return nil
			}
		}
	}
	return errors.New("Há uma camada mcpServers adicional com entradas conflitantes. A instalação preservou o arquivo original.")
}

func existingServerMap(servers map[string]any, name string) (map[string]any, error) {
	raw, exists := servers[name]
	if !exists || raw == nil {
		return map[string]any{}, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("Configuração inválida em %s. O arquivo original foi preservado.", name)
	}
	if m["url"] != nil || m["serverUrl"] != nil {
		return nil, fmt.Errorf("%s já é uma conexão remota. Use outro arquivo para instalar o conector local.", name)
	}
	return m, nil
}

func readEnvMap(server map[string]any, label string) (map[string]string, error) {
	raw, exists := server["env"]
	if !exists || raw == nil {
		return map[string]string{}, nil
	}
	out := make(map[string]string)
	switch typed := raw.(type) {
	case map[string]string:
		for k, v := range typed {
			out[k] = v
		}
	case map[string]any:
		for k, v := range typed {
			str, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("As variáveis de ambiente em %s devem ser textos.", label)
			}
			out[k] = str
		}
	default:
		return nil, fmt.Errorf("Configuração inválida em %s.", label)
	}
	return out, nil
}
