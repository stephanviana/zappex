import * as React from 'react';
import { callService } from '../lib/backend';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Select } from './ui/select';

interface Profiles {
  activeProfile: string;
  profiles: string[];
  executable?: string;
}
export function BrowserProfiles({
  onError,
  onNotice,
}: {
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}): React.JSX.Element {
  const [profiles, setProfiles] = React.useState<Profiles>();
  const [name, setName] = React.useState('');
  const [chrome, setChrome] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  React.useEffect(() => {
    void callService<Profiles>('BrowserProfiles')
      .then((result) => {
        setProfiles(result);
        setChrome(result.executable ?? '');
      })
      .catch((error: unknown) =>
        onError(
          error instanceof Error
            ? error.message
            : 'Não foi possível ler os perfis.',
        ),
      );
  }, [onError]);
  async function perform(action: string, value?: string): Promise<void> {
    setBusy(true);
    onError('');
    try {
      if (action === 'BrowserStopWorker') {
        await callService(action);
        onNotice('Executor desconectado. A pausa foi preservada.');
      } else {
        const result = await callService<Profiles>(
          action,
          ...(value === undefined ? [] : [value]),
        );
        setProfiles(result);
        setChrome(result.executable ?? '');
        onNotice('Configuração do navegador atualizada.');
      }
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
    <div className="my-4 space-y-3 border-t border-border pt-4">
      <label className="block text-sm">
        Perfil ativo
        <Select
          aria-label="Perfil ativo"
          value={profiles?.activeProfile ?? ''}
          disabled={busy || !profiles}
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
      </label>
      <div className="flex flex-wrap gap-2">
        <Input
          aria-label="Nome do novo perfil"
          placeholder="Nome do novo perfil"
          value={name}
          onChange={(event) => setName(event.target.value)}
        />
        <Button
          variant="outline"
          disabled={busy || !name.trim()}
          onClick={() => void perform('CreateBrowserProfile', name)}
        >
          Criar perfil
        </Button>
      </div>
      <p className="text-sm text-muted-foreground">
        Para trocar de perfil, desconecte o executor e feche a janela do Chrome
        dedicado. Cada perfil mantém seu próprio login.
      </p>
      <div className="flex flex-wrap gap-2">
        <Input
          aria-label="Executável do Chrome"
          placeholder="Caminho do Chrome (opcional)"
          value={chrome}
          onChange={(event) => setChrome(event.target.value)}
        />
        <Button
          variant="outline"
          disabled={busy}
          onClick={() => void perform('SetBrowserExecutable', chrome)}
        >
          Salvar caminho do Chrome
        </Button>
      </div>
      <Button
        variant="outline"
        disabled={busy}
        onClick={() => void perform('BrowserStopWorker')}
      >
        Desconectar executor
      </Button>
    </div>
  );
}
