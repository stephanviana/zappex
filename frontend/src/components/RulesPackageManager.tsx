import * as React from 'react';
import { callService } from '../lib/backend';
import { Button } from './ui/button';
import { Icon } from './icons';
interface PackageInfo {
  available: boolean;
  version: string;
  hash: string;
  formatCount: number;
  path?: string;
  managed: boolean;
}
function encodeFile(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = (): void => {
      if (typeof reader.result === 'string')
        resolve(reader.result.slice(reader.result.indexOf(',') + 1));
      else reject(new Error('Não foi possível ler o pacote.'));
    };
    reader.onerror = (): void =>
      reject(new Error('Não foi possível ler o pacote.'));
    reader.readAsDataURL(file);
  });
}
export function RulesPackageManager({
  refresh,
  onNotice,
}: {
  refresh: () => Promise<void>;
  onNotice: (message: string) => void;
}): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const input = React.useRef<HTMLInputElement>(null);
  const [current, setCurrent] = React.useState<PackageInfo>();
  const [preview, setPreview] = React.useState<PackageInfo>();
  const [encoded, setEncoded] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState('');
  const [filename, setFilename] = React.useState('');
  async function open(): Promise<void> {
    setBusy(true);
    setError('');
    setPreview(undefined);
    setEncoded('');
    setFilename('');
    setCurrent(undefined);
    dialog.current?.showModal();
    try {
      setCurrent(await callService<PackageInfo>('CreativeRulesPackage'));
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível consultar o pacote atual.',
      );
    } finally {
      setBusy(false);
    }
  }
  async function select(file: File): Promise<void> {
    setPreview(undefined);
    setEncoded('');
    setError('');
    setFilename(file.name);
    if (
      !/\.zip$/i.test(file.name) ||
      file.size > 16 * 1024 * 1024 ||
      !file.size
    ) {
      setError('Escolha um pacote ZIP de até 16 MB.');
      return;
    }
    setBusy(true);
    try {
      const data = await encodeFile(file);
      const result = await callService<PackageInfo>(
        'PreviewCreativeRulesPackage',
        data,
      );
      setEncoded(data);
      setPreview(result);
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível validar o pacote.',
      );
    } finally {
      setBusy(false);
    }
  }
  async function install(): Promise<void> {
    if (!preview || busy) return;
    setBusy(true);
    setError('');
    try {
      const result = await callService<PackageInfo>(
        'InstallCreativeRulesPackage',
        encoded,
        preview.hash,
      );
      setCurrent(result);
      setPreview(undefined);
      setEncoded('');
      setFilename('');
      await refresh();
      onNotice(
        `Creative Rules ${result.version} instalado. Seus formatos pessoais foram preservados.`,
      );
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível instalar o pacote.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <Button variant="outline" onClick={() => void open()}>
        <Icon name="package" />
        Pacote Creative Rules
      </Button>
      <dialog
        ref={dialog}
        className="document-dialog"
        aria-label="Pacote Creative Rules"
        onCancel={(event) => {
          if (busy) event.preventDefault();
        }}
      >
        <header className="panel-heading">
          <h2>Pacote Creative Rules</h2>
          <Button
            variant="ghost"
            size="icon"
            disabled={busy}
            aria-label="Fechar pacote Creative Rules"
            onClick={() => dialog.current?.close()}
          >
            <Icon name="close" />
          </Button>
        </header>
        <div className="scroll-area space-y-4">
          {error && (
            <p role="alert" className="notice warning">
              {error}
            </p>
          )}
          <section aria-label="Pacote atual">
            <h3 className="font-semibold">Pacote atual</h3>
            <p>
              {current?.available
                ? `${current.version} · ${current.formatCount} ${current.formatCount === 1 ? 'formato' : 'formatos'}`
                : busy
                  ? 'Consultando pacote…'
                  : 'Nenhum pacote oficial disponível.'}
            </p>
            {current?.path && (
              <p className="text-xs text-muted-foreground break-all mt-2">
                {current.path}
              </p>
            )}
          </section>
          <p className="text-sm text-muted-foreground">
            Instale ou atualize as instruções oficiais escolhendo um pacote ZIP
            com checksums. Os formatos pessoais e as instruções de produções já
            reservadas são preservados.
          </p>
          <input
            ref={input}
            type="file"
            accept=".zip"
            aria-label="Arquivo do pacote Creative Rules"
            disabled={busy}
            className="sr-only"
            onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = '';
              if (file) void select(file);
            }}
          />
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => input.current?.click()}
          >
            Selecionar pacote ZIP
          </Button>
          {filename && <p className="text-sm break-all">{filename}</p>}
          {preview && (
            <section
              aria-label="Prévia do pacote"
              className="rounded-lg border p-4 space-y-2"
            >
              <h3 className="font-semibold">{preview.version}</h3>
              <p>
                {preview.formatCount}{' '}
                {preview.formatCount === 1 ? 'formato' : 'formatos'} · checksums
                conferidos
              </p>
              <p className="text-xs text-muted-foreground">
                As versões oficiais anteriores permanecem armazenadas. O novo
                pacote será usado nas próximas reservas.
              </p>
            </section>
          )}
        </div>
        <footer className="panel-heading flex-wrap mt-4 border-t pt-4">
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => dialog.current?.close()}
          >
            Fechar
          </Button>
          <Button disabled={busy || !preview} onClick={() => void install()}>
            {busy ? 'Processando…' : 'Instalar pacote'}
          </Button>
        </footer>
      </dialog>
    </>
  );
}
