import * as React from 'react';
import {
  type EnvironmentInfo,
  type FormatCatalogueEntry,
} from '../lib/backend';
import type { Preferences } from '../lib/preferences';
import { ScreenHeader } from './ScreenHeader';
import { Icon } from './icons';
import { Card } from './ui/card';
import { Button } from './ui/button';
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
      </div>
    </section>
  );
}
