import * as React from 'react';
import {
  callService,
  installMcp,
  type ConnectionOverview,
} from '../lib/backend';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Badge } from './ui/badge';
import { Icon } from './icons';

interface Setup {
  command: string;
  args: string[];
  env: Record<string, string>;
  json: string;
}
interface Props {
  agents: NonNullable<ConnectionOverview['agents']>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}

export function McpAgentsPanel({
  agents,
  onError,
  onNotice,
}: Props): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const [target, setTarget] = React.useState('manual');
  const [workspace, setWorkspace] = React.useState('');
  const [setup, setSetup] = React.useState<Setup | null>(null);
  const [busy, setBusy] = React.useState(false);
  const [problem, setProblem] = React.useState('');
  const [result, setResult] = React.useState('');
  async function connect(): Promise<void> {
    setBusy(true);
    setProblem('');
    setResult('');
    setSetup(null);
    try {
      if (target === 'codex' || target === 'antigravity') {
        const installed = await installMcp(target, workspace.trim());
        setResult(installed.configFile);
        onNotice('Configuração salva. Reabra o agente para conectar o MCP.');
      } else {
        setSetup(await callService<Setup>('MCPSetup', workspace.trim()));
      }
    } catch (error) {
      setProblem(
        error instanceof Error ? error.message : 'Falha ao preparar a conexão.',
      );
    } finally {
      setBusy(false);
    }
  }
  async function copy(): Promise<void> {
    try {
      if (setup) {
        await navigator.clipboard.writeText(setup.json);
        onNotice('Configuração MCP copiada.');
      }
    } catch {
      onError('Não foi possível copiar. Selecione o texto da configuração.');
    }
  }
  return (
    <section className="mb-4 space-y-4" aria-label="Agentes MCP">
      <div>
        <h2 className="flex items-center gap-2 text-lg font-semibold">
          <Icon name="terminal" />
          Agentes MCP
        </h2>
        <p className="text-sm text-muted-foreground">
          Conecte o agente que prepara e acompanha seus pedidos.
        </p>
      </div>
      {agents.length ? (
        agents.map((agent) => (
          <div
            key={agent.id}
            className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border p-3"
          >
            <div className="min-w-0">
              <p className="break-words font-semibold">{agent.name}</p>
              {agent.version && (
                <p className="break-words text-xs text-muted-foreground">
                  Versão {agent.version}
                </p>
              )}
            </div>
            <Badge variant="success">Conectado</Badge>
          </div>
        ))
      ) : (
        <p className="rounded-lg border border-border p-3 text-sm text-muted-foreground">
          Nenhum agente conectado. Abra seu agente com o MCP do FlashFlow
          configurado.
        </p>
      )}
      <Button
        variant="outline"
        size="sm"
        onClick={() => dialog.current?.showModal()}
      >
        Conectar outro agente
      </Button>
      <dialog
        ref={dialog}
        aria-label="Conectar outro agente"
        onCancel={(event) => {
          if (busy) event.preventDefault();
        }}
        className="m-auto w-[min(40rem,92vw)] max-h-[90vh] overflow-y-auto rounded-xl border border-border bg-card p-5 text-foreground backdrop:bg-black/60"
      >
        <div className="space-y-4">
          <h3 className="text-lg font-semibold">Conectar outro agente</h3>
          <p className="text-sm text-muted-foreground">
            Use um agente com suporte a MCP local por stdio. O FlashFlow deve
            permanecer aberto.
          </p>
          <label className="block space-y-2 text-sm">
            <span>Agente</span>
            <select
              aria-label="Agente MCP"
              value={target}
              disabled={busy}
              onChange={(event) => {
                setTarget(event.target.value);
                setSetup(null);
                setProblem('');
                setResult('');
              }}
              className="h-10 w-full rounded-lg border border-input bg-background px-3"
            >
              <option value="manual">Outro agente compatível com MCP</option>
              <option value="codex">Codex</option>
              <option value="antigravity">Antigravity</option>
            </select>
          </label>
          <label className="block space-y-2 text-sm">
            <span>Pasta de trabalho do agente (opcional)</span>
            <Input
              value={workspace}
              disabled={busy}
              onChange={(event) => {
                setWorkspace(event.target.value);
                setSetup(null);
                setResult('');
              }}
              placeholder="Padrão do FlashFlow"
            />
          </label>
          <Button disabled={busy} onClick={() => void connect()}>
            {busy
              ? 'Aguarde…'
              : target === 'manual'
                ? 'Gerar configuração'
                : 'Instalar MCP'}
          </Button>
          {problem && (
            <p role="alert" className="text-sm text-destructive">
              {problem}
            </p>
          )}
          {result && (
            <div className="space-y-2 rounded-lg border border-border p-3 text-sm">
              <p>
                Configuração salva. A conexão aparecerá quando o agente iniciar
                o MCP.
              </p>
              <p className="break-all font-mono text-xs">{result}</p>
            </div>
          )}
          {setup && (
            <div className="space-y-3 text-sm">
              <p>
                Adicione o servidor flashflow nas configurações MCP do seu
                agente. Se ele solicitar campos separados, use o comando, os
                argumentos e as variáveis de ambiente abaixo.
              </p>
              <pre
                tabIndex={0}
                className="max-h-64 overflow-auto rounded-lg border border-border bg-background p-3 text-xs"
              >
                {setup.json}
              </pre>
              <p className="text-xs text-muted-foreground">
                Alguns agentes usam outro formato de arquivo. Preserve os
                valores de command, args e env.
              </p>
              <Button size="sm" variant="outline" onClick={() => void copy()}>
                Copiar configuração
              </Button>
            </div>
          )}
          <div className="flex justify-end border-t border-border pt-3">
            <Button
              variant="outline"
              disabled={busy}
              onClick={() => dialog.current?.close()}
            >
              Fechar
            </Button>
          </div>
        </div>
      </dialog>
    </section>
  );
}
