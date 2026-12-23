import { AlertTriangle, CheckCircle2, Loader2, Search, Trash2, X } from 'lucide-react';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  batchDownShelfSameContent,
  previewSameContentItems,
  type SameContentDownShelfResponse,
  type SameContentGroup,
  type SameContentSourceItem,
} from '../detailAndBatchApi';
import { itemErrorMessage } from '../api';

export interface SameContentDownShelfModalProps {
  open: boolean;
  onClose: () => void;
  /** 自动模式：同步某主账号后发现被平台删除的商品列表 */
  initialSourceCookieId?: string;
  initialSourceItemId?: string;
  initialSourceItems?: SameContentSourceItem[];
  onDone: () => Promise<void> | void;
}

const targetKey = (cookieId: string, itemId: string) => `${cookieId}::${itemId}`;

export const SameContentDownShelfModal: React.FC<SameContentDownShelfModalProps> = ({
  open,
  onClose,
  initialSourceCookieId,
  initialSourceItemId,
  initialSourceItems,
  onDone,
}) => {
  const [titleQuery, setTitleQuery] = useState('');
  const [matchPrice, setMatchPrice] = useState(false);
  const [deleteLocal, setDeleteLocal] = useState(true);
  const [loading, setLoading] = useState(false);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState('');
  const [groups, setGroups] = useState<SameContentGroup[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [result, setResult] = useState<SameContentDownShelfResponse | null>(null);

  const runPreview = useCallback(async (params: {
    source_cookie_id?: string;
    source_item_id?: string;
    source_items?: SameContentSourceItem[];
    exclude_cookie_ids?: string[];
    match_price?: boolean;
  }) => {
    setLoading(true);
    setError('');
    setResult(null);
    try {
      const res = await previewSameContentItems(params);
      setGroups(res.groups || []);
      const allKeys = new Set<string>();
      for (const g of res.groups || []) {
        for (const m of g.matches) {
          allKeys.add(targetKey(m.cookie_id, m.item_id));
        }
      }
      setSelected(allKeys);
    } catch (err: unknown) {
      setError(itemErrorMessage(err, '查找同内容商品失败'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) {
      setGroups([]);
      setSelected(new Set());
      setResult(null);
      setError('');
      setTitleQuery('');
      return;
    }
    if (initialSourceItems && initialSourceItems.length > 0) {
      void runPreview({
        source_items: initialSourceItems,
        exclude_cookie_ids: initialSourceCookieId ? [initialSourceCookieId] : undefined,
        match_price: matchPrice,
      });
    } else if (initialSourceCookieId && initialSourceItemId) {
      void runPreview({
        source_cookie_id: initialSourceCookieId,
        source_item_id: initialSourceItemId,
        match_price: matchPrice,
      });
    }
  }, [open, initialSourceCookieId, initialSourceItemId, initialSourceItems, runPreview, matchPrice]);

  const allMatches = useMemo(
    () => groups.flatMap(g => g.matches),
    [groups],
  );

  if (!open) return null;

  const handleManualSearch = () => {
    const trimmed = titleQuery.trim();
    if (!trimmed) {
      setError('请输入要查找的商品完整标题');
      return;
    }
    void runPreview({
      source_items: [{ item_title: trimmed }],
      exclude_cookie_ids: initialSourceCookieId ? [initialSourceCookieId] : undefined,
      match_price: matchPrice,
    });
  };

  const toggleOne = (key: string) => {
    setSelected(prev => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const handleExecute = async () => {
    const targets = allMatches
      .filter(m => selected.has(targetKey(m.cookie_id, m.item_id)))
      .map(m => ({ cookie_id: m.cookie_id, item_id: m.item_id }));
    if (targets.length === 0) {
      setError('请至少勾选一个要下架的商品');
      return;
    }
    if (!confirm(`确认批量下架选中的 ${targets.length} 个商品吗？\n${deleteLocal ? '下架成功后将同时删除本地记录。' : '将保留本地记录。'}`)) {
      return;
    }
    setRunning(true);
    setError('');
    try {
      const res = await batchDownShelfSameContent({ targets, delete_local: deleteLocal });
      setResult(res);
      await onDone();
    } catch (err: unknown) {
      setError(itemErrorMessage(err, '批量下架执行失败'));
    } finally {
      setRunning(false);
    }
  };

  return createPortal(
    <div className="modal-overlay-centered" onClick={e => { if (e.target === e.currentTarget && !running) onClose(); }}>
      <div className="modal-container w-full" style={{ maxWidth: '820px', maxHeight: '90vh' }}>
        <div className="modal-header flex items-center justify-between">
          <div>
            <h3 className="text-xl font-extrabold text-gray-900">批量下架同内容商品</h3>
            <p className="mt-1 text-xs text-gray-500">
              主账号商品删除/下架后，查找其他子账号下同标题商品并一键批量下架（串行限速、遇风控立即停止）。
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={running}
            className="rounded-xl p-2 hover:bg-gray-100 disabled:opacity-40"
          >
            <X className="h-5 w-5 text-gray-500" />
          </button>
        </div>

        <div className="modal-body overflow-y-auto space-y-4">
          <div className="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs leading-5 text-amber-800">
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
            <div>
              说明：本功能调用项目已验证的闲鱼 PC <strong>下架接口</strong>（<code className="font-mono">mtop.taobao.idle.item.downshelf/2.0</code>，可逆）。平台“彻底删除”接口暂无官方公开文档支持，为避免不可逆误删，默认采用安全下架 + 可选清理本地记录。
            </div>
          </div>

          {!initialSourceItemId && !(initialSourceItems && initialSourceItems.length > 0) && (
            <div className="flex flex-wrap items-center gap-2">
              <input
                className="ios-input min-w-[240px] flex-1 rounded-xl px-4 py-2.5 text-sm"
                placeholder="输入商品标题进行跨账号精确匹配（忽略多余空格与大小写）"
                value={titleQuery}
                onChange={e => setTitleQuery(e.target.value)}
                onKeyDown={e => { if (e.key === 'Enter') handleManualSearch(); }}
              />
              <button
                type="button"
                onClick={handleManualSearch}
                disabled={loading}
                className="ios-btn-primary inline-flex items-center gap-1.5 rounded-xl px-4 py-2.5 text-xs font-bold disabled:opacity-50"
              >
                <Search className="h-3.5 w-3.5" />
                查找
              </button>
            </div>
          )}

          <div className="flex flex-wrap items-center gap-4 text-xs font-bold text-gray-700">
            <label className="inline-flex cursor-pointer items-center gap-1.5">
              <input type="checkbox" checked={matchPrice} onChange={e => setMatchPrice(e.target.checked)} className="h-4 w-4" />
              同时匹配价格
            </label>
            <label className="inline-flex cursor-pointer items-center gap-1.5">
              <input type="checkbox" checked={deleteLocal} onChange={e => setDeleteLocal(e.target.checked)} className="h-4 w-4" />
              下架成功后同时删除后台本地记录
            </label>
          </div>

          {error && (
            <div className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-xs font-bold text-red-700">
              {error}
            </div>
          )}

          {loading ? (
            <div className="flex items-center justify-center gap-2 py-12 text-sm text-gray-500">
              <Loader2 className="h-5 w-5 animate-spin text-brand" />
              正在扫描其他账号的同内容商品...
            </div>
          ) : result ? (
            <div className="space-y-3">
              <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs font-bold text-emerald-800">
                执行完成：共 {result.total} 项，成功下架 {result.succeeded} 项，失败 {result.failed} 项，跳过 {result.skipped} 项
                {result.stopped_reason ? `（中止原因：${result.stopped_reason}）` : ''}
              </div>
              <div className="max-h-72 space-y-2 overflow-y-auto">
                {result.results.map(row => (
                  <div
                    key={targetKey(row.cookie_id, row.item_id)}
                    className={`flex items-center justify-between rounded-xl border px-3 py-2.5 text-xs ${
                      row.success ? 'border-emerald-100 bg-emerald-50/40' : 'border-red-100 bg-red-50/40'
                    }`}
                  >
                    <div className="min-w-0">
                      <div className="font-bold text-gray-900">账号 {row.cookie_id} · ID: {row.item_id}</div>
                      <div className="text-[11px] text-gray-500">
                        {row.message || row.status}{row.local_deleted ? ' · 已删本地' : ''}
                      </div>
                    </div>
                    {row.success ? (
                      <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
                    ) : (
                      <span className="shrink-0 font-bold text-red-600">{row.status}</span>
                    )}
                  </div>
                ))}
              </div>
            </div>
          ) : groups.length === 0 ? (
            <div className="py-12 text-center text-sm text-gray-400">
              未在其他账号中找到同内容商品
            </div>
          ) : (
            <div className="space-y-4">
              <div className="flex items-center justify-between text-xs">
                <span className="font-bold text-gray-700">共匹配 {allMatches.length} 个商品，已选 {selected.size} 个</span>
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => setSelected(new Set(allMatches.map(m => targetKey(m.cookie_id, m.item_id))))}
                    className="font-bold text-brand hover:underline"
                  >
                    全选
                  </button>
                  <button
                    type="button"
                    onClick={() => setSelected(new Set())}
                    className="font-bold text-gray-500 hover:underline"
                  >
                    清空
                  </button>
                </div>
              </div>
              <div className="max-h-80 space-y-3 overflow-y-auto">
                {groups.map((group, gi) => (
                  <div key={`${group.source_item_id || group.source_title}-${gi}`} className="rounded-xl border border-gray-200 p-3 space-y-2">
                    <div className="text-xs font-extrabold text-gray-900">
                      源商品：{group.source_title}
                      {group.source_price ? <span className="ml-2 text-gray-500">¥{group.source_price}</span> : null}
                    </div>
                    <div className="space-y-1.5">
                      {group.matches.map(m => {
                        const key = targetKey(m.cookie_id, m.item_id);
                        return (
                          <label
                            key={key}
                            className="flex cursor-pointer items-center gap-3 rounded-lg border border-gray-100 bg-gray-50/70 px-3 py-2 hover:bg-gray-100"
                          >
                            <input
                              type="checkbox"
                              checked={selected.has(key)}
                              onChange={() => toggleOne(key)}
                              className="h-4 w-4 shrink-0"
                            />
                            {m.item_image ? (
                              <img src={m.item_image} alt="" className="h-10 w-10 shrink-0 rounded-lg object-cover border border-gray-200" />
                            ) : (
                              <div className="h-10 w-10 shrink-0 rounded-lg bg-gray-200" />
                            )}
                            <div className="min-w-0 flex-1">
                              <div className="truncate text-xs font-bold text-gray-900">{m.item_title}</div>
                              <div className="text-[11px] text-gray-500">
                                {m.account_nickname} · ID: {m.item_id} · ¥{m.item_price}
                              </div>
                            </div>
                          </label>
                        );
                      })}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>

        <div className="modal-footer flex justify-end gap-3">
          <button
            type="button"
            onClick={onClose}
            disabled={running}
            className="rounded-xl bg-gray-100 px-5 py-3 text-sm font-bold text-gray-700 hover:bg-gray-200 disabled:opacity-40"
          >
            {result ? '完成' : '取消'}
          </button>
          {!result && (
            <button
              type="button"
              onClick={() => void handleExecute()}
              disabled={running || selected.size === 0}
              className="inline-flex items-center gap-2 rounded-xl bg-red-600 px-6 py-3 text-sm font-bold text-white hover:bg-red-700 disabled:opacity-50"
            >
              {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
              {running ? '正在批量下架...' : `批量下架选中 (${selected.size})`}
            </button>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default SameContentDownShelfModal;
