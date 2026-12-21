import axios from 'axios'
import { API_BASE } from '@/config'
import { loadReaderPrefs } from '@/utils/readerPrefs'

// 空字符串表示「跟随全局默认字体」，不写入服务端覆盖
export const INHERIT_DEFAULT_FONT = ''

const CACHE_PREFIX = 'moyue.book_font.'

function cacheKey(bookId) {
  return `${CACHE_PREFIX}${bookId}`
}

export function cachedBookFont(bookId) {
  try {
    return localStorage.getItem(cacheKey(bookId)) || INHERIT_DEFAULT_FONT
  } catch {
    return INHERIT_DEFAULT_FONT
  }
}

function writeCache(bookId, value) {
  try {
    if (value) localStorage.setItem(cacheKey(bookId), value)
    else localStorage.removeItem(cacheKey(bookId))
  } catch {
    /* 忽略存储异常 */
  }
}

// 删除字体后清掉本地缓存，避免某些书仍按缓存里的失效字体渲染
export function clearBookFontCache() {
  try {
    Object.keys(localStorage)
      .filter((k) => k.startsWith(CACHE_PREFIX))
      .forEach((k) => localStorage.removeItem(k))
  } catch {
    /* 忽略存储异常 */
  }
}

export function defaultReaderFont() {
  return loadReaderPrefs().fontFamily
}

export const bookFontApi = {
  // 读取单本书的字体覆盖；失败时退回本地缓存，保证阅读页不因设置接口异常而阻塞
  async get(bookId) {
    try {
      const { data } = await axios.get(`${API_BASE}/books/${bookId}/font`)
      const value = data?.font_family || INHERIT_DEFAULT_FONT
      writeCache(bookId, value)
      return value
    } catch {
      return cachedBookFont(bookId)
    }
  },

  async save(bookId, value) {
    await axios.put(`${API_BASE}/books/${bookId}/font`, { font_family: value })
    writeCache(bookId, value)
  },

  async clear(bookId) {
    await axios.delete(`${API_BASE}/books/${bookId}/font`)
    writeCache(bookId, INHERIT_DEFAULT_FONT)
  }
}
