import type { FlowRpcValue } from '@flow-batch/protocol';
import type { Page } from 'playwright-core';
import {
  FlowBrowserError,
  type AssetInput,
  type AssetListing,
} from './contracts.js';
import { ExecutionError } from './executor/errors.js';
import { readBrowserRpc } from './executor/rpc.js';
import { readListedImage } from './executor/rpc-media.js';
import { listProjectAssets } from './media.js';
import { requireIdleProject } from './session.js';

async function readAssets(
  page: Page,
  input: AssetInput,
  signal: AbortSignal,
): Promise<FlowRpcValue['projectAssets']> {
  try {
    const result = await readBrowserRpc(
      page,
      {
        projectId: input.projectId,
        rpcId: 'Zzl0ze',
        mediaKind: 'assets',
        payload: [`projects/${input.projectId}`, null, null, null, [1]],
      },
      signal,
    );
    if (!result.projectAssets)
      throw new FlowBrowserError(
        'flow_listing_invalid',
        'O Flow não confirmou a listagem do projeto.',
      );
    return result.projectAssets;
  } catch (error) {
    if (!(error instanceof ExecutionError)) throw error;
    if (error.code === 'flow_session_missing' && input.scope === undefined)
      return;
    throw new FlowBrowserError(error.code, error.message);
  }
}

export async function inspectAssets(
  page: Page,
  input: AssetInput,
  imageId?: string,
): Promise<AssetListing> {
  if (input.scope === 'current-view') return listProjectAssets(page, input);
  const { projectId } = input;
  await requireIdleProject(page, projectId, 'rpc');
  const signal = AbortSignal.timeout(15000);
  const listing = await readAssets(page, input, signal);
  if (!listing) return listProjectAssets(page, input);
  let selected = listing.assets.slice(0, input.limit);
  if (imageId !== undefined) {
    const image = selected.find(
      (asset) => asset.kind === 'image' && asset.mediaId === imageId,
    );
    selected =
      image &&
      (await readListedImage(
        page,
        projectId,
        imageId,
        image.operationId,
        signal,
      ))
        ? [image]
        : [];
  }
  await requireIdleProject(page, projectId, 'rpc');
  return {
    projectId,
    scope: 'project',
    assets: selected.map(({ mediaId, title, kind }) => ({
      mediaId,
      title,
      kind,
    })),
    // The RPC response alone does not prove that there are no further pages.
    reachedEnd: false,
    unidentifiedTilesSeen: listing.skipped,
  };
}
