import {
  AlertTriangle,
  ArrowDownToLine,
  ArrowLeft,
  ArrowRight,
  Bot,
  Box,
  ExternalLink,
  ImagePlus,
  Link2,
  Loader2,
  RefreshCw,
  Save,
  Star,
  Trash2,
  VideoOff,
  X,
} from 'lucide-react';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { Item } from '../models';
import {
  editItemOnPlatform,
  getItemPlatformDetail,
  unpublishItemOnPlatform,
  type ImageDraftEntry,
  type ItemPlatformDetail,
} from '../detailAndBatchApi';
import { itemErrorMessage } from '../api';

export interface ItemDetailModalProps {
  item: Item | null;
  accountNickname: string;
  open: boolean;
  onClose: () => void;
  onUpdated: () => Promise<void> | void;
  onConfigureDelivery: (item: Item) => void;
  onOpenAISettings: (item: Item) => void;
  onOpenStock?: (item: Item) => void;
  onFindSameContent: (item: Item) => void;
  onDeleteLocal: (item: Item) => Promise<void> | void;
}

const formatCents = (cents: number): string => (cents > 0 ? (cents / 100).toFixed(2) : '');

export const ItemDetailModal: React.FC<ItemDetailModalProps> = ({
  item,
  accountNickname,
  open,
  onClose,
  onUpdated,
  onConfigureDelivery,
  onOpenAISettings,
  onOpenStock,
  onFindSameContent,
  onDeleteLocal,
}) => {
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [unpublishing, setUnpublishing] = useState(false);
  const [detail, setDetail] = useState<ItemPlatformDetail | null>(null);
  const [loadError, setLoadError] = useState('');
  const [actionMessage, setActionMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);

  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [price, setPrice] = useState('');
  const [images, setImages] = useState<ImageDraftEntry[]>([]);
  const [imagesDirty, setImagesDirty] = useState(false);
  const [activeImageIdx, setActiveImageIdx] = useState(0);

  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const objectURLsRef = useRef<string[]>([]);

  const revokeObjectURLs = useCallback(() => {
    for (const url of objectURLsRef.current) {
      URL.revokeObjectURL(url);
    }
    objectURLsRef.current = [];
  }, []);

  useEffect(() => revokeObjectURLs, [revokeObjectURLs]);

  const loadDetail = useCallback(async () => {
    if (!item) return;
    setLoading(true);
    setLoadError('');
    setActionMessage(null);
    revokeObjectURLs();
    try {
      const data = await getItemPlatformDetail(item.cookie_id, item.item_id);
      setDetail(data);
      setTitle(data.title || item.item_title || '');
      setDescription(data.description || item.item_description || '');
      setPrice(formatCents(data.price_cents) || (item.item_price || '').replace(/^[¥￥]\s*/, ''));
      const initialImages: ImageDraftEntry[] = (data.images || []).map(img => ({
        kind: 'existing',
        url: img.url,
      }));
      setImages(initialImages);
      setImagesDirty(false);
      setActiveImageIdx(0);
    } catch (err: unknown) {
      setDetail(null);
      setLoadError(itemErrorMessage(err, '读取闲鱼平台最新详情失败，当前显示本地缓存信息'));
      setTitle(item.item_title || '');
      setDescription(item.item_description || '');
      setPrice((item.item_price || '').replace(/^[¥￥]\s*/, ''));
      setImages(item.item_image ? [{ kind: 'existing', url: item.item_image }] : []);
      setImagesDirty(false);
      setActiveImageIdx(0);
    } finally {
      setLoading(false);
    }
  }, [item, revokeObjectURLs]);

  useEffect(() => {
    if (open && item) {
      void loadDetail();
    } else if (!open) {
      revokeObjectURLs();
      setDetail(null);
      setLoadError('');
      setActionMessage(null);
    }
  }, [open, item, loadDetail, revokeObjectURLs]);

  if (!open || !item) return null;

  const goofishURL = `https://www.goofish.com/item?id=${encodeURIComponent(item.item_id)}`;
  const activeImage = images[activeImageIdx] ?? images[0];

  const handleAddFiles = (files: FileList | null) => {
    if (!files || files.length === 0) return;
    const remain = 9 - images.length;
    if (remain <= 0) {
      setActionMessage({ type: 'error', text: '商品主图最多 9 张' });
      return;
    }
    const picked = Array.from(files)
      .filter(f => f.type.startsWith('image/'))
      .slice(0, remain);
    if (picked.length === 0) {
      setActionMessage({ type: 'error', text: '请选择图片格式文件（JPG / PNG / WebP 等）' });
      return;
    }
    const nextEntries: ImageDraftEntry[] = picked.map(file => {
      const url = URL.createObjectURL(file);
      objectURLsRef.current.push(url);
      return { kind: 'upload', url, file };
    });
    setImages(prev => [...prev, ...nextEntries]);
    setImagesDirty(true);
    setActionMessage(null);
    if (fileInputRef.current) fileInputRef.current.value = '';
  };

  const handleMoveImage = (idx: number, delta: number) => {
    const target = idx + delta;
    if (target < 0 || target >= images.length) return;
    setImages(prev => {
      const copy = [...prev];
      const [moved] = copy.splice(idx, 1);
      copy.splice(target, 0, moved);
      return copy;
    });
    setImagesDirty(true);
    setActiveImageIdx(target);
  };

  const handleSetMain = (idx: number) => {
    if (idx <= 0 || idx >= images.length) return;
    setImages(prev => {
      const copy = [...prev];
      const [moved] = copy.splice(idx, 1);
      copy.unshift(moved);
      return copy;
    });
    setImagesDirty(true);
    setActiveImageIdx(0);
  };

  const handleRemoveImage = (idx: number) => {
    setImages(prev => {
      if (prev.length <= 1) {
        setActionMessage({ type: 'error', text: '至少保留 1 张商品图片' });
        return prev;
      }
      const next = prev.filter((_, i) => i !== idx);
      setActiveImageIdx(curr => Math.max(0, Math.min(curr, next.length - 1)));
      setImagesDirty(true);
      return next;
    });
  };

  const handleSaveToPlatform = async () => {
    if (!title.trim()) {
      setActionMessage({ type: 'error', text: '商品标题不能为空' });
      return;
    }
    if (imagesDirty && images.length === 0) {
      setActionMessage({ type: 'error', text: '至少保留 1 张商品图片' });
      return;
    }
    if (!detail) {
      setActionMessage({ type: 'error', text: '未读取到平台可编辑详情，请先点右上角刷新重试' });
      return;
    }
    setSaving(true);
    setActionMessage(null);
    try {
      const res = await editItemOnPlatform(item.cookie_id, item.item_id, {
        title: title.trim(),
        description: description.trim(),
        price: detail.multi_spec ? undefined : price.trim() || undefined,
        images: imagesDirty ? images : undefined,
      });
      setActionMessage({ type: 'success', text: '已保存并同步到闲鱼平台！' });
      setImagesDirty(false);
      setImages((res.images || []).map(img => ({ kind: 'existing', url: img.url })));
      setActiveImageIdx(0);
      await onUpdated();
      // 刷新平台详情以保持快照一致。
      void loadDetail();
    } catch (err: unknown) {
      setActionMessage({ type: 'error', text: itemErrorMessage(err, '同步修改到闲鱼失败') });
    } finally {
      setSaving(false);
    }
  };

  const handleUnpublish = async () => {
    if (!confirm(`确认将商品「${title || item.item_id}」在闲鱼平台下架吗？\n（可随时在闲鱼重新上架）`)) return;
    setUnpublishing(true);
    setActionMessage(null);
    try {
      await unpublishItemOnPlatform(item.cookie_id, item.item_id);
      setActionMessage({ type: 'success', text: '商品已在闲鱼平台下架' });
      await onUpdated();
      void loadDetail();
    } catch (err: unknown) {
      setActionMessage({ type: 'error', text: itemErrorMessage(err, '平台下架失败') });
    } finally {
      setUnpublishing(false);
    }
  };

  return createPortal(
    <div className="modal-overlay-centered" onClick={e => { if (e.target === e.currentTarget) onClose(); }}>
      <div className="modal-container w-full" style={{ maxWidth: '1040px', maxHeight: '92vh' }}>
        <div className="modal-header flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-xl font-extrabold text-gray-900">商品详情</h3>
              <span className="rounded-md bg-blue-50 px-2 py-0.5 text-xs font-bold text-blue-700">{accountNickname}</span>
              {detail?.status === '0' && (
                <span className="rounded-md bg-emerald-50 px-2 py-0.5 text-xs font-bold text-emerald-700">在售中</span>
              )}
              {detail?.status === '-2' && (
                <span className="rounded-md bg-amber-50 px-2 py-0.5 text-xs font-bold text-amber-700">已下架</span>
              )}
            </div>
            <p className="mt-1 text-xs text-gray-500">
              商品 ID: <span className="select-all font-mono">{item.item_id}</span>
              {detail?.category_name ? ` · 类目: ${detail.category_name}` : item.item_category ? ` · 类目 ID: ${item.item_category}` : ''}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => void loadDetail()}
              disabled={loading}
              className="inline-flex items-center gap-1.5 rounded-xl bg-gray-100 px-3 py-2 text-xs font-bold text-gray-700 hover:bg-gray-200 disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新详情
            </button>
            <a
              href={goofishURL}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 rounded-xl bg-gray-100 px-3 py-2 text-xs font-bold text-gray-700 hover:bg-gray-200"
            >
              <ExternalLink className="h-3.5 w-3.5" />
              去闲鱼查看
            </a>
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl p-2 hover:bg-gray-100 transition-colors"
              aria-label="关闭商品详情"
            >
              <X className="h-5 w-5 text-gray-500" />
            </button>
          </div>
        </div>

        <div className="modal-body overflow-y-auto space-y-5">
          {loadError && (
            <div className="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs leading-5 text-amber-800">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
              <div>{loadError}</div>
            </div>
          )}

          {actionMessage && (
            <div className={`rounded-xl px-4 py-3 text-xs font-bold ${
              actionMessage.type === 'success'
                ? 'border border-emerald-200 bg-emerald-50 text-emerald-700'
                : 'border border-red-200 bg-red-50 text-red-700'
            }`}>
              {actionMessage.text}
            </div>
          )}

          {loading ? (
            <div className="flex flex-col items-center justify-center py-20 text-gray-400">
              <Loader2 className="h-8 w-8 animate-spin text-brand mb-3" />
              <div className="text-sm font-bold">正在从闲鱼读取最新商品详情与图片...</div>
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
              {/* 左侧：主图预览 + 图片管理 + 视频说明 */}
              <div className="space-y-4 lg:col-span-5">
                <div className="aspect-square w-full overflow-hidden rounded-2xl border border-gray-200 bg-gray-100 relative">
                  {activeImage ? (
                    <img src={activeImage.url} alt="" className="h-full w-full object-contain bg-black/5" />
                  ) : (
                    <div className="flex h-full w-full items-center justify-center text-gray-300">
                      <Box className="h-12 w-12" />
                    </div>
                  )}
                  {activeImageIdx === 0 && activeImage && (
                    <span className="absolute left-2.5 top-2.5 rounded-lg bg-brand px-2 py-0.5 text-[11px] font-bold text-white shadow">
                      主图
                    </span>
                  )}
                  {activeImage?.kind === 'upload' && (
                    <span className="absolute right-2.5 top-2.5 rounded-lg bg-amber-500 px-2 py-0.5 text-[11px] font-bold text-white shadow">
                      待上传
                    </span>
                  )}
                </div>

                {/* 图片编辑区 */}
                <div className="rounded-2xl border border-gray-200 bg-gray-50/70 p-3.5 space-y-3">
                  <div className="flex items-center justify-between">
                    <div className="text-xs font-extrabold text-gray-700">
                      商品图片 ({images.length}/9){imagesDirty ? ' · 未保存' : ''}
                    </div>
                    <button
                      type="button"
                      onClick={() => fileInputRef.current?.click()}
                      disabled={images.length >= 9 || !detail}
                      className="inline-flex items-center gap-1 rounded-lg bg-brand px-2.5 py-1.5 text-[11px] font-bold text-white hover:bg-brand-highlight disabled:opacity-40"
                    >
                      <ImagePlus className="h-3.5 w-3.5" />
                      添加图片
                    </button>
                    <input
                      ref={fileInputRef}
                      type="file"
                      accept="image/*"
                      multiple
                      className="hidden"
                      onChange={e => handleAddFiles(e.target.files)}
                    />
                  </div>

                  <div className="grid grid-cols-3 gap-2">
                    {images.map((img, idx) => (
                      <div
                        key={`${img.url}-${idx}`}
                        className={`group relative overflow-hidden rounded-xl border bg-white ${
                          idx === activeImageIdx ? 'border-brand ring-2 ring-brand/30' : 'border-gray-200'
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => setActiveImageIdx(idx)}
                          className="block aspect-square w-full overflow-hidden"
                        >
                          <img src={img.url} alt="" className="h-full w-full object-cover" />
                        </button>
                        {idx === 0 && (
                          <span className="absolute left-1 top-1 rounded bg-brand/90 px-1 py-0.5 text-[9px] font-bold text-white">
                            主图
                          </span>
                        )}
                        {img.kind === 'upload' && (
                          <span className="absolute right-1 top-1 rounded bg-amber-500/90 px-1 py-0.5 text-[9px] font-bold text-white">
                            新图
                          </span>
                        )}
                        {detail && (
                          <div className="flex items-center justify-between border-t border-gray-100 bg-white px-1 py-1">
                            <div className="flex items-center gap-0.5">
                              <button
                                type="button"
                                onClick={() => handleMoveImage(idx, -1)}
                                disabled={idx === 0}
                                title="前移"
                                className="rounded p-0.5 text-gray-500 hover:bg-gray-100 disabled:opacity-30"
                              >
                                <ArrowLeft className="h-3 w-3" />
                              </button>
                              <button
                                type="button"
                                onClick={() => handleMoveImage(idx, 1)}
                                disabled={idx === images.length - 1}
                                title="后移"
                                className="rounded p-0.5 text-gray-500 hover:bg-gray-100 disabled:opacity-30"
                              >
                                <ArrowRight className="h-3 w-3" />
                              </button>
                            </div>
                            <div className="flex items-center gap-0.5">
                              {idx > 0 && (
                                <button
                                  type="button"
                                  onClick={() => handleSetMain(idx)}
                                  title="设为主图"
                                  className="rounded p-0.5 text-amber-500 hover:bg-amber-50"
                                >
                                  <Star className="h-3 w-3" />
                                </button>
                              )}
                              <button
                                type="button"
                                onClick={() => handleRemoveImage(idx)}
                                title="移除图片"
                                className="rounded p-0.5 text-red-500 hover:bg-red-50"
                              >
                                <Trash2 className="h-3 w-3" />
                              </button>
                            </div>
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                </div>

                {/* 视频区：如实说明官方/网页端无视频上传接口 */}
                <div className="rounded-2xl border border-gray-200 bg-gray-50/70 p-3.5 space-y-2">
                  <div className="flex items-center gap-1.5 text-xs font-extrabold text-gray-700">
                    <VideoOff className="h-4 w-4 text-gray-400" />
                    商品视频
                  </div>
                  {detail?.video_url ? (
                    <video src={detail.video_url} controls preload="metadata" className="w-full rounded-xl bg-black max-h-48" />
                  ) : (
                    <p className="text-[11px] leading-5 text-gray-500">
                      经核实：闲鱼官方开放平台（<code className="font-mono">alibaba.idle.isv.media.upload</code> 仅支持图片）及 PC 网页端 MTOP 均<strong>不支持上传或编辑商品视频</strong>。如需添加/更换视频，请前往闲鱼 App 操作。
                    </p>
                  )}
                  <a
                    href={goofishURL}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 text-[11px] font-bold text-brand hover:underline"
                  >
                    <ExternalLink className="h-3 w-3" />
                    打开闲鱼商品页（请在 App 中上传视频）
                  </a>
                </div>
              </div>

              {/* 右侧：可编辑字段 + 规格库存 + 快捷操作 */}
              <div className="space-y-4 lg:col-span-7">
                <div className="space-y-1.5">
                  <label className="text-xs font-extrabold text-gray-700">商品标题</label>
                  <input
                    className="ios-input w-full rounded-xl px-4 py-3 text-sm font-bold"
                    value={title}
                    onChange={e => setTitle(e.target.value)}
                    placeholder="商品标题"
                  />
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div className="space-y-1.5">
                    <label className="text-xs font-extrabold text-gray-700">
                      售价（元）{detail?.multi_spec ? ' · 多规格请改库存/SKU' : ''}
                    </label>
                    <input
                      className="ios-input w-full rounded-xl px-4 py-3 text-sm font-bold disabled:opacity-60"
                      value={price}
                      disabled={Boolean(detail?.multi_spec)}
                      onChange={e => setPrice(e.target.value)}
                      placeholder="例如 9.90"
                    />
                  </div>
                  <div className="space-y-1.5">
                    <label className="text-xs font-extrabold text-gray-700">当前库存</label>
                    <div className="flex items-center justify-between rounded-xl border border-gray-200 bg-gray-50 px-4 py-3 text-sm font-bold text-gray-800">
                      <span>{detail ? detail.quantity : '未知'} 件</span>
                      {onOpenStock && (
                        <button
                          type="button"
                          onClick={() => onOpenStock(item)}
                          className="text-xs font-bold text-brand hover:underline"
                        >
                          调整库存
                        </button>
                      )}
                    </div>
                  </div>
                </div>

                <div className="space-y-1.5">
                  <label className="text-xs font-extrabold text-gray-700">商品描述</label>
                  <textarea
                    className="ios-input h-44 w-full resize-y rounded-xl px-4 py-3 text-sm leading-6"
                    value={description}
                    onChange={e => setDescription(e.target.value)}
                    placeholder="商品描述"
                  />
                </div>

                {detail?.multi_spec && detail.skus.length > 0 && (
                  <div className="rounded-2xl border border-gray-200 bg-gray-50/70 p-3.5">
                    <div className="mb-2 text-xs font-extrabold text-gray-700">多规格 SKU（{detail.skus.length} 项）</div>
                    <div className="max-h-40 space-y-1.5 overflow-y-auto">
                      {detail.skus.map(sku => (
                        <div key={sku.key} className="flex items-center justify-between rounded-lg bg-white px-3 py-2 text-xs border border-gray-100">
                          <span className="font-bold text-gray-800 truncate">{sku.label || sku.key}</span>
                          <span className="shrink-0 text-gray-500">
                            ¥{formatCents(sku.price_cents) || '0.00'} · 库存 {sku.quantity}
                          </span>
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                {/* 快捷操作矩阵 */}
                <div className="grid grid-cols-2 gap-2.5 pt-2 sm:grid-cols-3">
                  <button
                    type="button"
                    onClick={() => onConfigureDelivery(item)}
                    className="flex items-center justify-center gap-1.5 rounded-xl bg-contrast px-3 py-2.5 text-xs font-bold text-on-contrast hover:bg-contrast/90"
                  >
                    <Link2 className="h-3.5 w-3.5" />
                    发货规则
                  </button>
                  <button
                    type="button"
                    onClick={() => onOpenAISettings(item)}
                    className="flex items-center justify-center gap-1.5 rounded-xl bg-gray-100 px-3 py-2.5 text-xs font-bold text-gray-700 hover:bg-gray-200"
                  >
                    <Bot className="h-3.5 w-3.5" />
                    AI 客服
                  </button>
                  <button
                    type="button"
                    onClick={() => onFindSameContent(item)}
                    className="flex items-center justify-center gap-1.5 rounded-xl bg-blue-50 px-3 py-2.5 text-xs font-bold text-blue-700 hover:bg-blue-100"
                  >
                    <ArrowDownToLine className="h-3.5 w-3.5" />
                    同内容批量下架
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleUnpublish()}
                    disabled={unpublishing}
                    className="flex items-center justify-center gap-1.5 rounded-xl bg-amber-50 px-3 py-2.5 text-xs font-bold text-amber-700 hover:bg-amber-100 disabled:opacity-50"
                  >
                    {unpublishing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <ArrowDownToLine className="h-3.5 w-3.5" />}
                    闲鱼平台下架
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      void onDeleteLocal(item);
                      onClose();
                    }}
                    className="flex items-center justify-center gap-1.5 rounded-xl bg-red-50 px-3 py-2.5 text-xs font-bold text-red-600 hover:bg-red-100"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    仅删本地记录
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>

        <div className="modal-footer flex flex-wrap items-center justify-end gap-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl bg-gray-100 px-5 py-3 text-sm font-bold text-gray-700 hover:bg-gray-200"
          >
            关闭
          </button>
          <button
            type="button"
            onClick={() => void handleSaveToPlatform()}
            disabled={saving || loading || !detail}
            className="ios-btn-primary inline-flex items-center gap-2 rounded-xl px-6 py-3 text-sm font-bold disabled:opacity-50"
          >
            {saving ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
            {saving ? '正在同步到闲鱼...' : '保存并同步到闲鱼'}
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default ItemDetailModal;
