import * as React from 'react';
import {
  readDraft,
  writeDraft,
  type DraftSnapshot,
} from '../lib/draft-storage';
import { releaseProduct } from '../lib/order-draft';

export function useDraftRecovery(
  snapshot: DraftSnapshot,
  restore: (snapshot: DraftSnapshot) => void,
  onError: (message: string) => void,
): { loading: boolean; saved: boolean; failed: boolean } {
  const [loading, setLoading] = React.useState(true);
  const [saved, setSaved] = React.useState(false);
  const [failed, setFailed] = React.useState(false);
  const callbacks = React.useRef({ restore, onError });
  callbacks.current = { restore, onError };
  const writes = React.useRef<Promise<void>>(Promise.resolve());
  const writable = React.useRef(false);
  React.useEffect(() => {
    let active = true;
    void readDraft()
      .then((draft) => {
        if (!active) {
          draft?.products.forEach(releaseProduct);
          return;
        }
        if (draft) callbacks.current.restore(draft);
        writable.current = true;
      })
      .catch(() => {
        if (active) {
          setFailed(true);
          callbacks.current.onError(
            'Não foi possível recuperar o rascunho. O conteúdo salvo foi preservado.',
          );
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return (): void => {
      active = false;
    };
  }, []);
  React.useEffect(() => {
    if (loading || !writable.current) return;
    let active = true;
    setSaved(false);
    writes.current = writes.current
      .catch(() => {})
      .then(async () => {
        if (!active) return;
        await writeDraft(snapshot);
        if (active) {
          setSaved(true);
          setFailed(false);
        }
      })
      .catch(() => {
        if (active) {
          setFailed(true);
          callbacks.current.onError(
            'Não foi possível guardar o rascunho neste dispositivo. Mantenha o app aberto para salvar o pedido.',
          );
        }
      });
    return (): void => {
      active = false;
    };
  }, [snapshot, loading]);
  return { loading, saved, failed };
}
