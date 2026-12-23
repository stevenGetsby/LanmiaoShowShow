import { describe, expect, test } from 'vitest';
import { extractXianyuItemIDFromText } from './ChatItemLinkCard';

describe('extractXianyuItemIDFromText', () => {
  test('从闲鱼商品链接提取商品 ID', () => {
    expect(extractXianyuItemIDFromText('请问这个还在吗 https://www.goofish.com/item?id=1109393949004')).toBe('1109393949004');
    expect(extractXianyuItemIDFromText('https://h5.m.goofish.com/item?spm=a21ybx&id=987654321&category=1')).toBe('987654321');
    expect(extractXianyuItemIDFromText('普通消息不包含商品链接')).toBeNull();
  });
});
