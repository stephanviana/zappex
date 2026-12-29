import { createSelection, type DraftProduct } from './order-draft';

export interface DraftSnapshot {
  version: 1;
  draftId: string;
  orderName: string;
  imageModel: string;
  videoModel: string;
  products: DraftProduct[];
}

function database(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('zappex-drafts', 1);
    request.onupgradeneeded = (): void => {
      request.result.createObjectStore('drafts');
    };
    request.onsuccess = (): void => resolve(request.result);
    request.onerror = (): void => reject(request.error);
    request.onblocked = (): void => reject(new Error('Armazenamento ocupado.'));
  });
}

async function transaction(
  mode: IDBTransactionMode,
  action: (store: IDBObjectStore) => IDBRequest,
): Promise<unknown> {
  const db = await database();
  try {
    return await new Promise((resolve, reject) => {
      const tx = db.transaction('drafts', mode);
      const request = action(tx.objectStore('drafts'));
      tx.oncomplete = (): void => resolve(request.result);
      tx.onerror = (): void => reject(tx.error);
      tx.onabort = (): void =>
        reject(tx.error ?? new Error('Gravação interrompida.'));
    });
  } finally {
    db.close();
  }
}

function record(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === 'object';
}
function productsValid(products: unknown): products is DraftProduct[] {
  return (
    Array.isArray(products) &&
    products.length <= 30 &&
    products.every(
      (p: unknown) =>
        record(p) &&
        typeof p.id === 'string' &&
        typeof p.name === 'string' &&
        typeof p.information === 'string' &&
        typeof p.expanded === 'boolean' &&
        (p.primaryKey === null || typeof p.primaryKey === 'string') &&
        Array.isArray(p.groups) &&
        p.groups.every(
          (g: unknown) =>
            record(g) &&
            typeof g.id === 'string' &&
            (g.mode === 'standard' || g.mode === 'clone') &&
            typeof g.format === 'string' &&
            typeof g.cloneMode === 'string' &&
            typeof g.count === 'number' &&
            Number.isFinite(g.count),
        ) &&
        [p.references, p.additional].every(
          (items: unknown) =>
            Array.isArray(items) &&
            items.every(
              (item: unknown) =>
                record(item) &&
                typeof item.key === 'string' &&
                item.file instanceof File,
            ),
        ),
    )
  );
}

export async function readDraft(): Promise<DraftSnapshot | null> {
  const value = await transaction('readonly', (store) => store.get('current'));
  if (value === undefined) return null;
  if (
    !record(value) ||
    value.version !== 1 ||
    typeof value.draftId !== 'string' ||
    typeof value.orderName !== 'string' ||
    typeof value.imageModel !== 'string' ||
    typeof value.videoModel !== 'string' ||
    !productsValid(value.products)
  ) {
    throw new Error('O rascunho salvo tem um formato incompatível.');
  }
  const restore = (
    items: DraftProduct['references'],
  ): DraftProduct['references'] =>
    items.map(({ key, file }) => ({ ...createSelection(file), key }));
  return {
    version: 1,
    draftId: value.draftId,
    orderName: value.orderName,
    imageModel: value.imageModel,
    videoModel: value.videoModel,
    products: value.products.map((product) => ({
      ...product,
      references: restore(product.references),
      additional: restore(product.additional),
    })),
  };
}

export async function writeDraft(snapshot: DraftSnapshot): Promise<void> {
  const clean = (
    items: DraftProduct['references'],
  ): DraftProduct['references'] =>
    items.map((item) => ({ ...item, previewUrl: null }));
  await transaction('readwrite', (store) =>
    store.put(
      {
        ...snapshot,
        products: snapshot.products.map((product) => ({
          ...product,
          references: clean(product.references),
          additional: clean(product.additional),
        })),
      },
      'current',
    ),
  );
}
