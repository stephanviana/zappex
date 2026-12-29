export interface VideoRecord {
  id: string;
  product: string;
  video: string;
  take: string;
  model: string;
  aspect: string;
  prompt: string;
  copy: string;
  attempt: number;
  createdAt: number;
  filePath: string;
  fileSize: number;
  fileStatus: string;
  replacement: boolean;
}
export function fileSize(bytes: number): string {
  return `${(bytes / 1048576).toLocaleString('pt-BR', { maximumFractionDigits: 2 })} MB`;
}
export function filename(path: string): string {
  return path.split(/[\\/]/).pop() ?? path;
}
