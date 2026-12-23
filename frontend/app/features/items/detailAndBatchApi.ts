import { get, post, postForm, type RequestControlOptions } from '../../../shared/http/client';
import type { Item } from './models';

export interface ItemDetailImage {
  url: string;
  width: number;
  height: number;
  major: boolean;
}

export interface ItemDetailSku {
  key: string;
  label: string;
  price_cents: number;
  quantity: number;
}

export interface ItemPlatformDetail {
  item_id: string;
  status: string;
  title: string;
  description: string;
  price_cents: number;
  original_price_cents: number;
  category_id: string;
  category_name: string;
  channel_cat_id: string;
  tb_cat_id: string;
  quantity: number;
  multi_spec: boolean;
  skus: ItemDetailSku[];
  images: ItemDetailImage[];
  video_url?: string;
}

export interface ItemEditPlatformResult {
  item_id: string;
  title: string;
  description: string;
  price_cents: number;
  images: ItemDetailImage[];
  message: string;
  cookie_persisted: boolean;
}

export interface DeletedSyncItem {
  item_id: string;
  item_title: string;
  item_price: string;
  item_image?: string;
}

export interface SameContentSourceItem {
  item_id?: string;
  item_title: string;
  item_price?: string;
}

export interface SameContentMatch {
  cookie_id: string;
  account_nickname: string;
  item_id: string;
  item_title: string;
  item_price: string;
  item_image: string;
}

export interface SameContentGroup {
  source_item_id: string;
  source_title: string;
  source_price: string;
  matches: SameContentMatch[];
}

export interface SameContentPreviewResponse {
  success: boolean;
  groups: SameContentGroup[];
  total: number;
}

export interface SameContentDownShelfResult {
  cookie_id: string;
  item_id: string;
  success: boolean;
  status: string;
  message: string;
  local_deleted: boolean;
  cookie_persisted: boolean;
}

export interface SameContentDownShelfResponse {
  success: boolean;
  total: number;
  succeeded: number;
  failed: number;
  skipped: number;
  stopped_reason?: string;
  results: SameContentDownShelfResult[];
}

export interface ItemLookupResponse {
  success: boolean;
  found: boolean;
  item?: Item;
}

export const getItemPlatformDetail = async (
  cookieId: string,
  itemId: string,
  options?: RequestControlOptions,
): Promise<ItemPlatformDetail> => {
  const res = await get<{ success: boolean; data: ItemPlatformDetail }>(
    `/api/v1/items/${encodeURIComponent(cookieId)}/${encodeURIComponent(itemId)}/detail`,
    undefined,
    options,
  );
  return res.data;
};

export interface ImageDraftEntry {
  kind: 'existing' | 'upload';
  url: string;
  file?: File;
}

export const editItemOnPlatform = async (
  cookieId: string,
  itemId: string,
  payload: {
    title?: string;
    description?: string;
    price?: string;
    images?: ImageDraftEntry[];
  },
  options?: RequestControlOptions,
): Promise<ItemEditPlatformResult> => {
  const body = new FormData();
  if (payload.title !== undefined) body.set('title', payload.title);
  if (payload.description !== undefined) body.set('description', payload.description);
  if (payload.price !== undefined) body.set('price', payload.price);

  if (payload.images !== undefined) {
    const manifest: Array<{ type: 'existing'; url: string } | { type: 'upload'; index: number }> = [];
    let uploadIndex = 0;
    for (const entry of payload.images) {
      if (entry.kind === 'existing') {
        manifest.push({ type: 'existing', url: entry.url });
      } else if (entry.file) {
        manifest.push({ type: 'upload', index: uploadIndex });
        body.append('images', entry.file);
        uploadIndex += 1;
      }
    }
    body.set('image_manifest', JSON.stringify(manifest));
  }

  const res = await postForm<{ success: boolean; data: ItemEditPlatformResult }>(
    `/api/v1/items/${encodeURIComponent(cookieId)}/${encodeURIComponent(itemId)}/edit-platform`,
    body,
    options,
  );
  return res.data;
};

export const unpublishItemOnPlatform = async (
  cookieId: string,
  itemId: string,
  options?: RequestControlOptions,
): Promise<{ item_id: string; status: string; message: string; cookie_persisted: boolean }> => {
  const res = await post<{
    success: boolean;
    data: { item_id: string; status: string; message: string; cookie_persisted: boolean };
  }>(
    `/api/v1/items/${encodeURIComponent(cookieId)}/${encodeURIComponent(itemId)}/unpublish`,
    undefined,
    options,
  );
  return res.data;
};

export const lookupItemByID = async (
  itemId: string,
  options?: RequestControlOptions,
): Promise<ItemLookupResponse> => get<ItemLookupResponse>('/api/v1/items/lookup', { item_id: itemId }, options);

export const previewSameContentItems = async (
  req: {
    source_cookie_id?: string;
    source_item_id?: string;
    source_items?: SameContentSourceItem[];
    exclude_cookie_ids?: string[];
    match_price?: boolean;
  },
  options?: RequestControlOptions,
): Promise<SameContentPreviewResponse> =>
  post<SameContentPreviewResponse>('/api/v1/items/same-content/preview', req, options);

export const batchDownShelfSameContent = async (
  req: {
    targets: Array<{ cookie_id: string; item_id: string }>;
    delete_local?: boolean;
  },
  options?: RequestControlOptions,
): Promise<SameContentDownShelfResponse> =>
  post<SameContentDownShelfResponse>('/api/v1/items/same-content/downshelf', req, { timeoutMs: 180_000, ...options });
