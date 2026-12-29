import * as React from 'react';
import { useDraftRecovery } from './useDraftRecovery';
import {
  DEFAULT_IMAGE_MODEL,
  DEFAULT_VIDEO_MODEL,
  MATERIAL_LIMIT,
  VIDEO_MATERIAL_LIMIT,
  type FormatCatalogueEntry,
  type OrderProduct,
  type OrderGroup,
  type OrderDraft,
  type OrderSummary,
  uploadMaterial,
  createOrder,
} from '../lib/backend';
import {
  type DraftProduct,
  PRODUCT_MATERIAL_ACCEPT,
  createDraftProduct,
  createSelection,
  releaseProduct,
  releaseSelection,
} from '../lib/order-draft';

export interface DraftOptions {
  onRefreshFormats: () => Promise<void>;
  formats: FormatCatalogueEntry[];
  onCreated: (order: OrderSummary) => Promise<void>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}
export function useOrderDraft({
  onRefreshFormats,
  formats,
  onCreated,
  onError,
  onNotice,
}: DraftOptions): OrderDraftController {
  const standardFormats = React.useMemo(
    () => formats.filter((entry) => entry.id.split('/').at(-1) !== 'clone'),
    [formats],
  );
  const firstStandardId = standardFormats[0]?.id ?? '';
  const cloneFormats = React.useMemo(
    () => formats.filter((entry) => entry.id.split('/').at(-1) === 'clone'),
    [formats],
  );
  const hasCloneFormat = cloneFormats.length > 0;

  const [draftId, setDraftId] = React.useState<string>(() =>
    crypto.randomUUID(),
  );
  const [orderName, setOrderName] = React.useState('');
  const [imageModel, setImageModel] = React.useState(DEFAULT_IMAGE_MODEL);
  const [videoModel, setVideoModel] = React.useState(DEFAULT_VIDEO_MODEL);
  const [products, setProducts] = React.useState<DraftProduct[]>(() => [
    createDraftProduct(firstStandardId),
  ]);
  const [submitting, setSubmitting] = React.useState(false);

  const snapshot = React.useMemo(
    () => ({
      version: 1 as const,
      draftId,
      orderName,
      imageModel,
      videoModel,
      products,
    }),
    [draftId, orderName, imageModel, videoModel, products],
  );
  const recovery = useDraftRecovery(
    snapshot,
    (saved) => {
      setDraftId(saved.draftId);
      setOrderName(saved.orderName);
      setImageModel(saved.imageModel);
      setVideoModel(saved.videoModel);
      setProducts(saved.products);
    },
    onError,
  );

  const productsRef = React.useRef(products);
  productsRef.current = products;
  React.useEffect(() => {
    return (): void => {
      productsRef.current.forEach(releaseProduct);
    };
  }, []);

  React.useEffect(() => {
    if (!firstStandardId) return;
    setProducts((current) =>
      current.map((product) => ({
        ...product,
        groups: product.groups.map((group) =>
          group.mode === 'standard' && !group.format
            ? { ...group, format: firstStandardId }
            : group,
        ),
      })),
    );
  }, [firstStandardId]);

  function updateProduct(
    productId: string,
    updater: (product: DraftProduct) => DraftProduct,
  ): void {
    setProducts((current) =>
      current.map((item) => (item.id === productId ? updater(item) : item)),
    );
  }

  function addProduct(): string | null {
    if (products.length >= 30) return null;
    const product = createDraftProduct(firstStandardId);
    setProducts((current) => [...current, product]);
    return product.id;
  }

  function removeProduct(productId: string): void {
    setProducts((current) => {
      const target = current.find((item) => item.id === productId);
      if (target) releaseProduct(target);
      return current.filter((item) => item.id !== productId);
    });
  }

  function addMaterials(productId: string, fileList: FileList | null): void {
    if (!fileList?.length) return;
    const files = Array.from(fileList);
    const extensions = PRODUCT_MATERIAL_ACCEPT.split(',');
    const invalid = files.find(
      (file) =>
        !extensions.some((extension) =>
          file.name.toLowerCase().endsWith(extension),
        ) ||
        !file.size ||
        file.size > MATERIAL_LIMIT,
    );
    if (invalid) {
      onError(
        `${invalid.name}: use imagens ou documentos de até ${MATERIAL_LIMIT / 1024 / 1024} MB.`,
      );
      return;
    }
    onError('');
    const added = files.map(createSelection);
    updateProduct(productId, (product) => {
      const images = added.filter((selection) => selection.isImage);
      return {
        ...product,
        references: [...product.references, ...images],
        additional: [
          ...product.additional,
          ...added.filter((selection) => !selection.isImage),
        ],
        primaryKey: product.primaryKey ?? images[0]?.key ?? null,
      };
    });
  }

  function removeMaterial(productId: string, key: string): void {
    const product = products.find((entry) => entry.id === productId);
    const target = [
      ...(product?.references ?? []),
      ...(product?.additional ?? []),
    ].find((selection) => selection.key === key);
    if (target) releaseSelection(target);
    updateProduct(productId, (product) => {
      const references = product.references.filter((item) => item.key !== key);
      const primaryKey =
        product.primaryKey === key
          ? (references[0]?.key ?? null)
          : product.primaryKey;
      return {
        ...product,
        references,
        primaryKey,
        additional: product.additional.filter((item) => item.key !== key),
      };
    });
  }

  function selectCloneVideo(
    productId: string,
    fileList: FileList | null,
  ): void {
    const file = fileList?.[0];
    if (!file) return;
    if (
      !/\.mp4$/i.test(file.name) ||
      !file.size ||
      file.size > VIDEO_MATERIAL_LIMIT
    ) {
      onError(
        `${file.name}: use um vídeo MP4 de até ${VIDEO_MATERIAL_LIMIT / 1024 / 1024} MB.`,
      );
      return;
    }
    onError('');
    const selected = createSelection(file);
    products
      .find((product) => product.id === productId)
      ?.additional.filter((selection) => selection.isVideo)
      .forEach(releaseSelection);
    updateProduct(productId, (product) => {
      return {
        ...product,
        additional: [
          ...product.additional.filter((selection) => !selection.isVideo),
          selected,
        ],
      };
    });
  }

  function switchGroupMode(
    productId: string,
    groupId: string,
    mode: 'standard' | 'clone',
  ): void {
    updateProduct(productId, (product) => {
      return {
        ...product,
        groups: product.groups.map((group) =>
          group.id === groupId
            ? {
                ...group,
                mode,
                format:
                  mode === 'standard'
                    ? firstStandardId
                    : (cloneFormats[0]?.id ?? 'clone'),
              }
            : group,
        ),
      };
    });
  }

  async function handleSubmit(
    event: React.FormEvent<HTMLFormElement>,
  ): Promise<void> {
    event.preventDefault();
    if (submitting || recovery.loading) return;
    if (!products.length) {
      onError('Adicione pelo menos um produto.');
      return;
    }

    setSubmitting(true);
    onError('');
    onNotice('Importando os materiais e salvando o pedido…');
    try {
      const preparedProducts: OrderProduct[] = [];
      for (const product of products) {
        if (!product.name.trim()) {
          throw new Error('Informe o nome de todos os produtos.');
        }
        if (!product.primaryKey || product.references.length === 0) {
          throw new Error(
            `Escolha uma imagem de referência para ${product.name.trim() || 'o produto'}.`,
          );
        }
        const videos = product.additional.filter((item) => item.isVideo);
        const needsVideo = product.groups.some(
          (group) => group.mode === 'clone',
        );
        if (videos.length > 1) {
          throw new Error(
            'Use apenas um vídeo de referência por produto. Para outro vídeo, prepare outro lote.',
          );
        }
        if (needsVideo && videos.length === 0) {
          throw new Error(
            'Selecione um vídeo MP4 no campo Vídeo para clonagem.',
          );
        }
        if (product.groups.length === 0) {
          throw new Error(
            `Escolha pelo menos um formato para ${product.name.trim()}.`,
          );
        }

        const allSelections = [...product.references, ...product.additional];
        if (allSelections.length > 30) {
          throw new Error('Use até 30 materiais por produto.');
        }
        for (const selection of allSelections) {
          const limit = selection.isVideo
            ? VIDEO_MATERIAL_LIMIT
            : MATERIAL_LIMIT;
          if (!selection.file.size || selection.file.size > limit) {
            throw new Error(
              `${selection.file.name}: use até ${limit / 1024 / 1024} MB.`,
            );
          }
        }

        const importedIds = new Map<string, string>();
        for (const selection of allSelections) {
          const uploaded = await uploadMaterial(selection.file);
          importedIds.set(selection.key, uploaded.id);
        }

        const referenceId = importedIds.get(product.primaryKey);
        if (!referenceId) {
          throw new Error('Imagem principal não encontrada após importação.');
        }
        const videoReferenceId =
          videos.length === 1 ? importedIds.get(videos[0].key) : undefined;

        const groups: OrderGroup[] = product.groups.map((group) => {
          const isClone = group.mode === 'clone';
          if (isClone) {
            if (!videoReferenceId) {
              throw new Error(
                'Importe um único vídeo MP4 para clonar o formato.',
              );
            }
            return {
              id: group.id,
              format: group.format,
              count: Number(group.count),
              videoReferenceId,
              cloneMode: group.cloneMode,
            };
          }
          if (!group.format) {
            throw new Error('Selecione o formato padrão para cada criação.');
          }
          const definition = formats.find(
            (entry) =>
              entry.id === group.format || entry.legacyId === group.format,
          );
          if (!definition) {
            throw new Error(
              `Formato indisponível nas instruções locais: ${group.format}. Atualize os formatos.`,
            );
          }
          return {
            id: group.id,
            format: group.format,
            count: Number(group.count),
          };
        });

        preparedProducts.push({
          id: product.id,
          name: product.name.trim(),
          information: product.information,
          materials: [...new Set(importedIds.values())],
          referenceId,
          groups,
        });
      }

      const draft: OrderDraft = {
        id: draftId,
        name: orderName.trim(),
        products: preparedProducts,
        videoModel,
        imageModel,
      };
      const created = await createOrder(draft);
      products.forEach(releaseProduct);
      setDraftId(crypto.randomUUID());
      setOrderName('');
      setProducts([createDraftProduct(firstStandardId)]);
      await onCreated(created);
      onNotice(
        `Pedido ${created.number} salvo. Peça ao agente: “Prepare o pedido ${created.number}”.`,
      );
    } catch (error) {
      onNotice('');
      onError(
        error instanceof Error ? error.message : 'Não foi possível salvar.',
      );
    } finally {
      setSubmitting(false);
    }
  }

  return {
    orderName,
    setOrderName,
    imageModel,
    setImageModel,
    videoModel,
    setVideoModel,
    products,
    submitting: submitting || recovery.loading,
    draftSaved: recovery.saved,
    draftStorageFailed: recovery.failed,
    standardFormats,
    onRefreshFormats,
    firstStandardId,
    hasCloneFormat,
    cloneFormats,
    updateProduct,
    addProduct,
    removeProduct,
    addMaterials,
    removeMaterial,
    selectCloneVideo,
    switchGroupMode,
    handleSubmit,
  };
}
export interface OrderDraftController {
  draftSaved: boolean;
  draftStorageFailed: boolean;
  onRefreshFormats: () => Promise<void>;
  orderName: string;
  setOrderName: React.Dispatch<React.SetStateAction<string>>;
  imageModel: string;
  setImageModel: React.Dispatch<React.SetStateAction<string>>;
  videoModel: string;
  setVideoModel: React.Dispatch<React.SetStateAction<string>>;
  products: DraftProduct[];
  submitting: boolean;
  standardFormats: FormatCatalogueEntry[];
  firstStandardId: string;
  hasCloneFormat: boolean;
  cloneFormats: FormatCatalogueEntry[];
  updateProduct: (
    id: string,
    update: (product: DraftProduct) => DraftProduct,
  ) => void;
  addProduct: () => string | null;
  removeProduct: (id: string) => void;
  addMaterials: (id: string, files: FileList | null) => void;
  removeMaterial: (id: string, key: string) => void;
  selectCloneVideo: (id: string, files: FileList | null) => void;
  switchGroupMode: (
    id: string,
    group: string,
    mode: 'standard' | 'clone',
  ) => void;
  handleSubmit: (event: React.FormEvent<HTMLFormElement>) => Promise<void>;
}
