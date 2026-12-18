export const MATERIAL_LIMIT = 8 * 1024 * 1024;
export const VIDEO_MATERIAL_LIMIT = 64 * 1024 * 1024;
export const ORDER_GROUP_LIMIT = 64;
export const DEFAULT_IMAGE_MODEL = 'BELUGA_THINKING_MED';
export const DEFAULT_VIDEO_MODEL = 'veo_3_1_i2v_lite';
export const DEFAULT_CLONE_MODE = 'adapt-format';

export interface ModelOption {
  id: string;
  label: string;
}

export const FALLBACK_IMAGE_MODELS: ModelOption[] = [
  { id: 'BELUGA_THINKING_MED', label: 'Nano Banana 3' },
  { id: 'BELUGA', label: 'Nano Banana 2.1' },
  { id: 'HARBOR_SEAL', label: 'Nano Banana 2 Lite' },
  { id: 'GEM_PIX_2', label: 'Nano Banana Pro' },
];

export const FALLBACK_VIDEO_MODELS: ModelOption[] = [
  { id: 'veo_3_1_i2v_lite', label: 'Veo 3.1 Lite' },
  { id: 'veo_3_1_i2v_s_fast_portrait_ultra', label: 'Veo 3.1 Fast' },
  { id: 'veo_3_1_i2v_s_portrait', label: 'Veo 3.1 Quality' },
  { id: 'abra_i2v_8s', label: 'Omni 1.1 Flash' },
  { id: 'macaron_cookie_i2v_8s', label: 'Omni 1.2 Flash' },
];

export const FALLBACK_CLONE_MODES: ModelOption[] = [
  { id: 'adapt-format', label: 'Adaptar formato e criar nova copy' },
  {
    id: 'preserve-copy',
    label: 'Manter copy original e mudar cenário e avatar',
  },
];

export interface Material {
  id: string;
  name: string;
  mime: string;
  size: number;
  sha256: string;
  available: boolean;
}

export interface TakeImageSources {
  hook: 'hook';
  body: 'hook' | 'body';
  cta: 'hook' | 'body' | 'cta';
}

export interface OrderGroup {
  id: string;
  format: string;
  imageSources?: TakeImageSources;
  count: number;
  videoReferenceId?: string;
  cloneMode?: string;
}

export interface OrderProduct {
  id: string;
  name: string;
  information: string;
  materials: string[];
  referenceId: string;
  groups: OrderGroup[];
}

export interface OrderDraft {
  id: string;
  name: string;
  products: OrderProduct[];
  videoModel?: string;
  imageModel?: string;
}

export interface DispatchSummary {
  id: string;
  state: string;
  message: string;
  closure?: {
    note: string;
    at: number;
    originalMessage: string;
  };
}

export interface OrderSummary {
  partiallyCompleted?: boolean;
  id: string;
  number: number;
  cycle: number;
  name: string;
  state: string;
  createdAt: number;
  archivedAt: number | null;
  products: number;
  imageModel?: string;
  videoModel?: string;
  effectiveImageModel?: string;
  productItems: OrderProduct[];
  materials: Material[];
  dispatches: DispatchSummary[];
  counts: Record<string, number>;
  clearable: boolean;
  generationCounts: { images: number; videos: number };
  modelReplacement?: { id: string; imageModel: string; authorizedAt: number };
  lease: { worker: string; expiresAt: number } | null;
  preparationHash: string | null;
}

export interface OrderSnapshot {
  orders: OrderSummary[];
  databaseExists: boolean;
}

export interface ClearOrdersResult {
  cleared: number;
  nextNumber: number;
}

export interface FormatCatalogueEntry {
  version: number;
  id: string;
  name: string;
  format: string;
  label: string;
  path: string;
  metadataPath?: string;
  imageSources: TakeImageSources;
  images: number;
  videos: number;
  templates: {
    hook: { file: string; heading: string };
    body: { file: string; heading: string };
    cta: { file: string; heading: string };
  };
  scenePlan?: { minImages: number; maxImages: number };
}

export interface LibraryStatus {
  libraryId: string;
  revision: string | null;
  draftHash: string;
  changed: boolean;
  files: string[];
  configured: boolean;
  problem: string | null;
  format: 'modular' | 'document' | 'files';
}

export interface FormatsSnapshot {
  hash: string;
  formats: FormatCatalogueEntry[];
  status: LibraryStatus;
}

export interface EnvironmentInfo {
  rootDir: string;
  databasePath: string;
  materialsDir: string;
  libraryDir: string;
  videosDir: string;
  imageModels: ModelOption[];
  videoModels: ModelOption[];
  cloneModes: ModelOption[];
  defaultImageModel: string;
  defaultVideoModel: string;
  defaultCloneMode: string;
}

export interface LibraryFileContent {
  path: string;
  text: string;
}

export interface LibraryRevision {
  revision: string;
  libraryId: string;
  createdAt: number;
  message: string;
  files: Record<string, string>;
}

export interface CleanupSnapshot {
  materials: Material[];
  bytes: number;
}

export interface CleanupResult {
  removed: number;
  bytes: number;
}

const SERVICE = 'flow-batch-automator/desktop/internal/desktop.Service';

export async function callService<T>(
  method: string,
  ...args: unknown[]
): Promise<T> {
  const { Call } = await import('@wailsio/runtime');
  try {
    return await Call.ByName(`${SERVICE}.${method}`, ...args);
  } catch (error) {
    if (error instanceof Error) throw error;
    if (typeof error === 'string') throw new Error(error, { cause: error });
    if (
      typeof error === 'object' &&
      error !== null &&
      'message' in error &&
      typeof (error as { message: unknown }).message === 'string'
    ) {
      throw new Error((error as { message: string }).message, { cause: error });
    }
    throw new Error('Falha ao comunicar com o backend local.', {
      cause: error,
    });
  }
}

export async function listOrders(): Promise<OrderSnapshot> {
  return callService<OrderSnapshot>('ListOrders');
}

export async function getEnvironment(): Promise<EnvironmentInfo> {
  return callService<EnvironmentInfo>('Environment');
}

export async function getOrder(idOrNumber: string): Promise<OrderSummary> {
  return callService<OrderSummary>('GetOrder', idOrNumber);
}

export async function createOrder(draft: OrderDraft): Promise<OrderSummary> {
  return callService<OrderSummary>('CreateOrder', draft);
}

export async function clearOrders(ids: string[]): Promise<ClearOrdersResult> {
  return callService<ClearOrdersResult>('ClearOrders', ids);
}

export async function cancelOrder(id: string): Promise<OrderSummary> {
  return callService<OrderSummary>('CancelOrder', id);
}

export async function listFormats(): Promise<FormatsSnapshot> {
  return callService<FormatsSnapshot>('ListFormats');
}

export async function getLibraryStatus(): Promise<LibraryStatus> {
  return callService<LibraryStatus>('LibraryStatus');
}

export async function readLibraryFile(
  path: string,
  revision = '',
): Promise<LibraryFileContent> {
  return callService<LibraryFileContent>('ReadLibraryFile', path, revision);
}

export async function saveLibraryFile(
  path: string,
  text: string,
  expectedDraftHash: string,
): Promise<LibraryStatus> {
  return callService<LibraryStatus>(
    'SaveLibraryFile',
    path,
    text,
    expectedDraftHash,
  );
}

export async function publishLibrary(
  expectedDraftHash: string,
  message: string,
): Promise<LibraryRevision> {
  return callService<LibraryRevision>(
    'PublishLibrary',
    expectedDraftHash,
    message,
  );
}

export async function exportLibraryBackup(): Promise<string> {
  return callService<string>('ExportLibraryBackup');
}

export async function importLibraryBackup(
  rawJSON: string,
  expectedDraftHash: string,
): Promise<LibraryStatus> {
  return callService<LibraryStatus>(
    'ImportLibraryBackup',
    rawJSON,
    expectedDraftHash,
  );
}

export async function getCleanupCandidates(): Promise<CleanupSnapshot> {
  return callService<CleanupSnapshot>('CleanupCandidates');
}

export async function cleanupMaterials(ids: string[]): Promise<CleanupResult> {
  return callService<CleanupResult>('CleanupMaterials', ids);
}

export async function openFolder(target: 'library' | 'videos'): Promise<void> {
  return callService<void>('OpenFolder', target);
}

export async function uploadMaterial(file: File): Promise<Material> {
  const response = await fetch('/local-materials', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/octet-stream',
      'X-Flow-Filename': encodeURIComponent(file.name),
    },
    body: file,
  });
  const payload = (await response.json().catch(() => ({}))) as
    Material | { error?: string };
  if (!response.ok || !('id' in payload)) {
    throw new Error(
      'error' in payload && payload.error
        ? payload.error
        : 'Falha ao importar o material.',
    );
  }
  return payload;
}

export function materialUrl(id: string): string {
  return `/local-materials/${encodeURIComponent(id)}`;
}

export interface ClientOverview {
  id: string;
  extensionId: string;
  fingerprint: string;
  authorizedAt: number | null;
  revokedAt: number | null;
  connected: boolean;
}

export interface PairingRequest {
  id: string;
  clientId: string;
  extensionId: string;
  fingerprint: string;
  code: string;
  expiresAt: number;
  state: string;
}

export interface QueueTaskSummary {
  id: string;
  product: string;
  video: string;
  take: string;
  state: string;
  revision: number;
  result?: { filePath?: string; fileSize?: number } | null;
  lastError?: { code?: string; message?: string } | null;
}

export interface QueueSnapshot {
  running: boolean;
  operatorPaused?: boolean;
  blockedByReview: boolean;
  tasks: QueueTaskSummary[];
  counts: Record<string, number>;
}

export interface ConnectionOverview {
  apiListening: boolean;
  apiBaseUrl: string;
  apiError?: string;
  clients: ClientOverview[];
  pairingRequests: PairingRequest[];
  activeClientId?: string;
  queue?: QueueSnapshot;
}

export interface McpInstallResult {
  client: string;
  configFile: string;
  commandPath: string;
  workspace: string;
  server: string;
  backupFile?: string;
  updated: boolean;
}

export interface ConfirmedFile {
  taskId: string;
  product: string;
  video: string;
  take: string;
  filePath: string;
  fileSize: number;
}

export interface OrderDiagnosticReport {
  order: OrderSummary;
  queueRunning: boolean;
  operatorPaused: boolean;
  files: ConfirmedFile[];
}

export async function getConnectionStatus(): Promise<ConnectionOverview> {
  return callService<ConnectionOverview>('ConnectionStatus');
}

export async function approvePairing(
  requestId: string,
  code: string,
): Promise<ClientOverview> {
  return callService<ClientOverview>('ApprovePairing', requestId, code);
}

export async function cancelPairing(requestId: string): Promise<void> {
  return callService<void>('CancelPairing', requestId);
}

export async function revokeClient(clientId: string): Promise<void> {
  return callService<void>('RevokeClient', clientId);
}

export async function controlQueue(
  clientId: string,
  action: 'pause' | 'start',
): Promise<QueueSnapshot> {
  return callService<QueueSnapshot>('ControlQueue', clientId, action);
}

export async function getOrderDiagnostics(
  idOrNumber: string,
): Promise<OrderDiagnosticReport> {
  return callService<OrderDiagnosticReport>('OrderDiagnostics', idOrNumber);
}

export async function installMcp(
  client: 'antigravity' | 'codex',
  workspace = '',
): Promise<McpInstallResult> {
  return callService<McpInstallResult>('InstallMCP', client, workspace);
}

export async function seedCreativeRules(): Promise<LibraryStatus> {
  return callService<LibraryStatus>('SeedCreativeRules');
}
