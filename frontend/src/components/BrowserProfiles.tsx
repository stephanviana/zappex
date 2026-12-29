import * as React from 'react';
import { callService } from '../lib/backend';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Select } from './ui/select';
import { Icon } from './icons';
interface Profiles {
  activeProfile: string;
  profiles: string[];
  executable?: string;
}
export function BrowserProfiles({
  onError,
  onNotice,
  connected = false,
}: {
  onError: (message: string) => void;
  onNotice: (message: string) => void;
  connected?: boolean;
}): React.JSX.Element {
  const [profiles, setProfiles] = React.useState<Profiles>();
  const [name, setName] = React.useState('');
  const [creating, setCreating] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  React.useEffect(() => {
    let current = true;
    void callService<Profiles>('BrowserProfiles')
      .then((result) => {
        if (current) setProfiles(result);
      })
      .catch((error: unknown) => {
        if (current)
          onError(
            error instanceof Error
              ? error.message
              : 'Não foi possível ler os perfis.',
          );
      });
    return (): void => {
      current = false;
    };
  }, [onError]);
  async function perform(action: string, value: string): Promise<void> {
    setBusy(true);
    onError('');
    try {
      setProfiles(await callService<Profiles>(action, value));
      setCreating(false);
      setName('');
      onNotice('Configuração do navegador atualizada.');
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível atualizar a configuração.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="browser-profiles">
      <label className="block text-[13px] text-muted-foreground">
        Perfil ativo
        <div className="mt-2 flex flex-wrap items-center gap-3">
          <Select
            className="min-w-[160px] flex-1"
            aria-label="Perfil ativo"
            value={profiles?.activeProfile ?? ''}
            disabled={busy || !profiles || connected}
            onChange={(event) =>
              void perform('SelectBrowserProfile', event.target.value)
            }
          >
            {profiles?.profiles.map((profile) => (
              <option key={profile} value={profile}>
                {profile}
              </option>
            ))}
          </Select>
          <Button
            variant="outline"
            disabled={busy || connected}
            onClick={() => setCreating(!creating)}
          >
            <Icon name="plus" />
            Novo perfil
          </Button>
        </div>
      </label>
      {creating && (
        <div className="mt-3 flex flex-wrap gap-2">
          <Input
            aria-label="Nome do novo perfil"
            placeholder="Nome do novo perfil"
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
          <Button
            variant="outline"
            disabled={busy || connected || !name.trim()}
            onClick={() => void perform('CreateBrowserProfile', name)}
          >
            Criar perfil
          </Button>
        </div>
      )}
      <p className="my-5 text-xs leading-relaxed text-muted-foreground">
        Para mudar de perfil, desconecte o executor e feche o Chrome dedicado.
      </p>
    </div>
  );
}
