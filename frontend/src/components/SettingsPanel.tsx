import * as React from 'react';
import {
  callService,
  openFolder,
  type EnvironmentInfo,
  type FormatCatalogueEntry,
} from '../lib/backend';
import type { Preferences } from '../lib/preferences';
import { ScreenHeader } from './ScreenHeader';
import { AboutDialog } from './AboutDialog';
import { Icon } from './icons';
import { Card } from './ui/card';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Badge } from './ui/badge';
function Toggle({
  label,
  description,
  checked,
  change,
}: {
  label: string;
  description: string;
  checked: boolean;
  change: () => void;
}): React.JSX.Element {
  return (
    <div className="setting-row">
      <div>
        <strong>{label}</strong>
        <p>{description}</p>
      </div>
      <button
        type="button"
        role="switch"
        aria-label={label}
        aria-checked={checked}
        className="toggle"
        onClick={change}
      >
        <span />
      </button>
    </div>
  );
}
export function SettingsPanel({
  preferences,
  savePreferences,
  environment,
  formats,
  connected,
  onError,
  onNotice,
  onLibrary,
  onGuide,
}: {
  preferences: Preferences;
  savePreferences: (value: Preferences) => void;
  environment: EnvironmentInfo | null;
  formats: FormatCatalogueEntry[];
  connected: boolean;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
  onLibrary: () => void;
  onGuide: () => void;
}): React.JSX.Element {
  const [draft, setDraft] = React.useState(preferences);
  const [chrome, setChrome] = React.useState('');
  const [originalChrome, setOriginalChrome] = React.useState('');
  const [loaded, setLoaded] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  React.useEffect(() => {
    let current = true;
    void callService<{ executable?: string }>('BrowserProfiles')
      .then((result) => {
        if (current) {
          setChrome(result.executable ?? '');
          setOriginalChrome(result.executable ?? '');
          setLoaded(true);
        }
      })
      .catch((error: unknown) => {
        if (current)
          onError(
            error instanceof Error
              ? error.message
              : 'Não foi possível ler o navegador.',
          );
      });
    return (): void => {
      current = false;
    };
  }, [onError]);
  const dirty =
    JSON.stringify(draft) !== JSON.stringify(preferences) ||
    chrome !== originalChrome;
  async function save(): Promise<void> {
    setBusy(true);
    onError('');
    try {
      if (chrome !== originalChrome) {
        if (connected)
          throw new Error(
            'Desconecte o executor e feche o Chrome dedicado antes de alterar.',
          );
        const result = await callService<{ executable?: string }>(
          'SetBrowserExecutable',
          chrome,
        );
        setOriginalChrome(result.executable ?? '');
        setChrome(result.executable ?? '');
      }
      savePreferences(draft);
      onNotice('Configurações salvas.');
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível salvar as configurações.',
      );
    } finally {
      setBusy(false);
    }
  }
  async function folder(
    target: 'library' | 'videos' | 'workspace',
  ): Promise<void> {
    try {
      await openFolder(target);
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível abrir a pasta.',
      );
    }
  }
  return (
    <section className="screen" aria-label="Configurações">
      <ScreenHeader title="Configurações">
        <AboutDialog />
        <Button variant="outline" onClick={onGuide}>
          Primeiros passos
        </Button>
        <Button
          variant={dirty ? 'default' : 'outline'}
          disabled={busy || !dirty}
          onClick={() => void save()}
        >
          <Icon name="check" />
          {busy ? 'Salvando…' : 'Salvar alterações'}
        </Button>
      </ScreenHeader>
      <div className="page-content settings-grid">
        <Card className="settings-card">
          <header className="panel-heading">
            <h2 className="flex items-center gap-3">
              <Icon name="panel" className="h-5 w-5 text-[var(--link)]" />
              Densidade da interface
            </h2>
          </header>
          <div
            className="density-options"
            role="radiogroup"
            aria-label="Densidade da interface"
          >
            {(
              [
                { id: 'comfortable', label: 'Confortável' },
                { id: 'compact', label: 'Compacta' },
              ] as const
            ).map((option) => (
              <button
                type="button"
                role="radio"
                aria-checked={draft.density === option.id}
                className="density-option"
                key={option.id}
                onClick={() => setDraft({ ...draft, density: option.id })}
              >
                <span className={`density-preview ${option.id}`}>
                  <i />
                  <span>
                    {Array.from(
                      { length: option.id === 'compact' ? 8 : 6 },
                      (_, index) => (
                        <i key={index} />
                      ),
                    )}
                  </span>
                </span>
                <strong>{option.label}</strong>
              </button>
            ))}
          </div>
          <div className="mt-6 border-t pt-5">
            <Toggle
              label="Recolher menu lateral"
              description="Mostra apenas os ícones de navegação."
              checked={draft.collapsed}
              change={() => setDraft({ ...draft, collapsed: !draft.collapsed })}
            />
          </div>
        </Card>
        <Card className="settings-card">
          <header className="panel-heading">
            <h2 className="flex items-center gap-3">
              <Icon name="folder" className="h-5 w-5 text-[var(--link)]" />
              Pastas e navegador
            </h2>
          </header>
          <div className="space-y-3">
            {[
              {
                label: 'Pasta de trabalho do agente',
                path: environment?.agentWorkspace,
                target: 'workspace' as const,
                icon: 'terminal' as const,
              },
              {
                label: 'Biblioteca pessoal',
                path: environment?.libraryDir,
                target: 'library' as const,
                icon: 'book' as const,
              },
              {
                label: 'Vídeos gerados',
                path: environment?.videosDir,
                target: 'videos' as const,
                icon: 'video' as const,
              },
            ].map((item) => (
              <label key={item.target} className="block text-xs font-semibold">
                {item.label}
                <div className="path-field">
                  <Icon
                    name={item.icon}
                    className="h-4 w-4 shrink-0 text-muted-foreground"
                  />
                  <Input
                    readOnly
                    aria-label={item.label}
                    value={item.path ?? ''}
                    placeholder="Indisponível"
                    title={item.path}
                  />
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={`Abrir ${item.label.toLocaleLowerCase()}`}
                    disabled={!item.path}
                    onClick={() => void folder(item.target)}
                  >
                    <Icon name="folder" />
                  </Button>
                </div>
              </label>
            ))}
          </div>
          <label className="mt-4 pt-4 border-t block text-xs font-semibold">
            Executável do Chrome
            <div className="path-field">
              <Icon
                name="globe"
                className="h-4 w-4 shrink-0 text-muted-foreground"
              />
              <Input
                aria-label="Executável do Chrome"
                value={chrome}
                disabled={connected || !loaded || busy}
                onChange={(event) => setChrome(event.target.value)}
                placeholder="Detectar automaticamente"
              />
            </div>
          </label>
          <p className="mt-3 text-xs leading-relaxed text-muted-foreground">
            Feche o Chrome dedicado e desconecte o executor antes de alterar.
          </p>
        </Card>
        <Card className="settings-card">
          <header className="panel-heading">
            <h2 className="flex items-center gap-3">
              <Icon name="bell" className="h-5 w-5 text-[var(--link)]" />
              Notificações
            </h2>
          </header>
          <Toggle
            label="A fila precisa de atenção"
            description="Avise no aplicativo quando um take exigir revisão."
            checked={draft.reviewNotifications}
            change={() =>
              setDraft({
                ...draft,
                reviewNotifications: !draft.reviewNotifications,
              })
            }
          />
          <Toggle
            label="Pedido concluído"
            description="Avise quando todos os vídeos do pedido forem confirmados."
            checked={draft.completionNotifications}
            change={() =>
              setDraft({
                ...draft,
                completionNotifications: !draft.completionNotifications,
              })
            }
          />
          <Toggle
            label="Som de notificação"
            description="Toque um som breve junto com o aviso."
            checked={draft.sound}
            change={() => setDraft({ ...draft, sound: !draft.sound })}
          />
        </Card>
        <Card className="settings-card">
          <header className="panel-heading">
            <h2 className="flex items-center gap-3">
              <Icon name="book" className="h-5 w-5 text-[var(--link)]" />
              Regras criativas
            </h2>
            <Badge variant="default">{formats.length} formatos</Badge>
          </header>
          {[
            {
              label: 'Formatos oficiais',
              source: 'official',
              icon: 'shield' as const,
              detail: 'Disponíveis pelo pacote de regras criativas.',
            },
            {
              label: 'Formatos pessoais',
              source: 'personal',
              icon: 'edit' as const,
              detail: 'Suas cópias editáveis na pasta pessoal.',
            },
          ].map((item) => (
            <div className="rules-summary" key={item.source}>
              <span className="icon-tile">
                <Icon name={item.icon} />
              </span>
              <div>
                <strong>{item.label}</strong>
                <p>{item.detail}</p>
              </div>
              <strong className="ml-auto text-xl">
                {formats.filter((entry) => entry.source === item.source).length}
              </strong>
            </div>
          ))}
          <Button
            variant="outline"
            className="mt-5 self-start"
            onClick={onLibrary}
          >
            <Icon name="book" />
            Gerenciar biblioteca
          </Button>
        </Card>
      </div>
    </section>
  );
}
