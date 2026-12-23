import { ExternalLink, PackageOpen } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { lookupItemByID } from '../../items/detailAndBatchApi';
import type { Item } from '../../items/models';

const itemIDPattern = /(?:goofish\.com|fleamarket|taobao\.com)[^\s]*[?&]id=(\d{6,})/i;

/** 从聊天文本中提取闲鱼商品 ID；没有命中返回 null。 */
export const extractXianyuItemIDFromText = (text: string): string | null => {
  if (!text) return null;
  const match = itemIDPattern.exec(text);
  return match ? match[1] : null;
};

const lookupCache = new Map<string, Item | null>();

export interface ChatItemLinkCardProps {
  text: string;
}

/** ChatItemLinkCard 自动识别文本中的闲鱼商品链接并从本地商品库补全标题/主图/价格。 */
export const ChatItemLinkCard: React.FC<ChatItemLinkCardProps> = ({ text }) => {
  const itemID = extractXianyuItemIDFromText(text);
  const [item, setItem] = useState<Item | null>(() => (itemID ? (lookupCache.get(itemID) ?? null) : null));
  const [checked, setChecked] = useState<boolean>(() => (itemID ? lookupCache.has(itemID) : true));

  useEffect(() => {
    if (!itemID) return;
    if (lookupCache.has(itemID)) {
      setItem(lookupCache.get(itemID) ?? null);
      setChecked(true);
      return;
    }
    let cancelled = false;
    void lookupItemByID(itemID)
      .then(res => {
        const found = res.found && res.item ? res.item : null;
        lookupCache.set(itemID, found);
        if (!cancelled) {
          setItem(found);
          setChecked(true);
        }
      })
      .catch(() => {
        if (!cancelled) setChecked(true);
      });
    return () => {
      cancelled = true;
    };
  }, [itemID]);

  if (!itemID) return null;
  const detailURL = `https://www.goofish.com/item?id=${encodeURIComponent(itemID)}`;

  return (
    <a
      href={detailURL}
      target="_blank"
      rel="noreferrer"
      className="mt-1.5 flex w-[264px] max-w-full items-center gap-2.5 rounded-xl border border-sky-200 bg-white p-2 text-left shadow-sm transition hover:border-sky-400"
    >
      {item?.item_image ? (
        <img src={item.item_image} alt="" className="h-12 w-12 shrink-0 rounded-lg bg-slate-100 object-cover" />
      ) : (
        <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-400">
          <PackageOpen className="h-5 w-5" />
        </div>
      )}
      <div className="min-w-0 flex-1">
        <div className="line-clamp-2 text-xs font-bold text-slate-900">
          {item?.item_title || (checked ? `闲鱼商品 ID: ${itemID}` : '正在识别商品...')}
        </div>
        <div className="mt-0.5 flex items-center justify-between gap-2 text-[11px]">
          {item?.item_price ? (
            <span className="font-black text-amber-500">¥{String(item.item_price).replace(/^[¥￥]\s*/, '')}</span>
          ) : (
            <span className="text-slate-400">点击查看闲鱼详情</span>
          )}
          <ExternalLink className="h-3 w-3 shrink-0 text-slate-400" />
        </div>
      </div>
    </a>
  );
};

export default ChatItemLinkCard;
