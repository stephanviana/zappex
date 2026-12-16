import { sameId, validId } from './flow-response-id.js';
import { readyClip, videoRecord } from './flow-response-generation.js';
import { imageAsset } from './flow-response-image.js';

export interface ProjectAsset {
  mediaId: string;
  operationId: string;
  kind: 'image' | 'video';
  title: string;
}

export interface ProjectAssets {
  assets: ProjectAsset[];
  skipped: boolean;
}

function projectTitles(
  headers: unknown[],
  projectId: string,
): Map<string, string> {
  const titles = new Map<string, string>();
  for (const row of headers) {
    if (!Array.isArray(row) || !sameId(row[4], projectId) || !validId(row[0]))
      continue;
    const meta: unknown = row[3];
    if (!Array.isArray(meta) || !validId(meta[4])) continue;
    const title: unknown = meta[0];
    if (typeof title === 'string' && !/https?:\/\//i.test(title))
      titles.set(`${row[0]}:${meta[4]}`, title.slice(0, 500));
  }
  return titles;
}

// Only the media section contains the IDs accepted by as29s. The other
// sections may also contain project IDs, embedded references or video posters.
export function projectAssets(
  payload: unknown[],
  projectId: string,
): ProjectAssets | undefined {
  const [, headers, media] = payload;
  if (!Array.isArray(headers) || !Array.isArray(media)) return;
  const titles = projectTitles(headers, projectId);
  const found = new Map<string, ProjectAsset>();
  let skipped = false;
  for (const record of media as unknown[]) {
    if (
      !Array.isArray(record) ||
      !sameId(record[1], projectId) ||
      !validId(record[0]) ||
      !validId(record[2])
    ) {
      skipped = true;
      continue;
    }
    const kind = videoRecord(record) ? 'video' : 'image';
    if (kind === 'video' ? !readyClip(record).videoUrl : !imageAsset(record)) {
      skipped = true;
      continue;
    }
    const mediaId = record[0];
    const operationId = record[2];
    const key = mediaId.toLowerCase();
    const previous = found.get(key);
    if (
      previous &&
      (previous.kind !== kind || !sameId(previous.operationId, operationId))
    )
      return;
    found.set(key, {
      mediaId,
      operationId,
      kind,
      title: titles.get(`${operationId}:${mediaId}`) ?? '',
    });
  }
  return { assets: [...found.values()], skipped };
}
