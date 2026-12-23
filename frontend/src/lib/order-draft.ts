import { DEFAULT_CLONE_MODE } from './backend';

export const PRODUCT_MATERIAL_ACCEPT =
  '.png,.jpg,.jpeg,.webp,.pdf,.txt,.md,.json';
export const CLONE_VIDEO_ACCEPT = '.mp4';

export interface LocalSelection {
  key: string;
  file: File;
  isImage: boolean;
  isVideo: boolean;
  previewUrl: string | null;
}

export interface DraftGroup {
  id: string;
  mode: 'standard' | 'clone';
  format: string;
  cloneMode: string;
  count: number;
}

export interface DraftProduct {
  id: string;
  name: string;
  information: string;
  expanded: boolean;
  references: LocalSelection[];
  primaryKey: string | null;
  additional: LocalSelection[];
  groups: DraftGroup[];
}

export function createSelection(file: File): LocalSelection {
  const isImage = /\.(png|jpe?g|webp)$/i.test(file.name);
  const isVideo = /\.mp4$/i.test(file.name);
  return {
    key: crypto.randomUUID(),
    file,
    isImage,
    isVideo,
    previewUrl: isImage || isVideo ? URL.createObjectURL(file) : null,
  };
}

export function releaseSelection(selection: LocalSelection): void {
  if (selection.previewUrl) URL.revokeObjectURL(selection.previewUrl);
}

export function releaseProduct(product: DraftProduct): void {
  product.references.forEach(releaseSelection);
  product.additional.forEach(releaseSelection);
}

export function createDraftGroup(defaultFormat: string): DraftGroup {
  return {
    id: crypto.randomUUID(),
    mode: 'standard',
    format: defaultFormat,
    cloneMode: DEFAULT_CLONE_MODE,
    count: 3,
  };
}

export function createDraftProduct(defaultFormat: string): DraftProduct {
  return {
    id: crypto.randomUUID(),
    name: '',
    information: '',
    expanded: true,
    references: [],
    primaryKey: null,
    additional: [],
    groups: [createDraftGroup(defaultFormat)],
  };
}
