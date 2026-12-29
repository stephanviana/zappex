import * as React from 'react';
import {
  openFolder,
  type EnvironmentInfo,
  type FormatCatalogueEntry,
} from '../lib/backend';
import type { Preferences } from '../lib/preferences';
import { ScreenHeader } from './ScreenHeader';
import { Icon } from './icons';
import { Card } from './ui/card';
import { Button } from './ui/button';
import { Input } from './ui/input';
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
  onError,
  onNotice,
}: {
  preferences: Preferences;
  savePreferences: (value: Preferences) => void;
  environment: EnvironmentInfo | null;
  formats: FormatCatalogueEntry[];
  connected: boolean;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
  onLibrary: () => void;
}): React.JSX.Element {
  const [draft, setDraft] = React.useState(preferences);
  const dirty = JSON.stringify(draft) !== JSON.stringify(preferences);
  function save(): void {
    try {
      savePreferences(draft);
      onNotice('Configurações salvas.');
    } catch {
      onError('Não foi possível salvar as configurações.');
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
        <Button
          variant={dirty ? 'default' : 'outline'}
          disabled={!dirty}
          onClick={() => void save()}
        >
          <Icon name="check" />
          Salvar alterações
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
              Pastas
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
        </Card>
      </div>
    </section>
  );
}
