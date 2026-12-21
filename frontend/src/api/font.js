import axios from 'axios'
import { Capacitor } from '@capacitor/core'
import { getToken } from './auth'
import { API_BASE } from '@/config'
import { nativeUpload } from '@/utils/nativeHttp'

const FONT_API = `${API_BASE}/fonts`
const STYLE_ID = 'moyue-user-fonts'

function withToken(url) {
  const token = getToken()
  if (!token) return url
  const sep = url.includes('?') ? '&' : '?'
  return `${url}${sep}token=${encodeURIComponent(token)}`
}

// 自定义字体在 CSS 中的 family 名只由数字 ID 组成，避免文件名/中文进入 CSS 标识符
export function userFontFamily(font) {
  return `"MoyueUserFont_${font.id}", serif`
}

export function fontFileUrl(font) {
  const url = `${FONT_API}/${font.id}/file`
  // EPUB 阅读页可能在 blob:/srcdoc 文档里注入 @font-face，相对路径会按 blob: 基址解析而失败，
  // 因此这里统一补成绝对地址；原生端 API_BASE 本身已是完整 http(s) 地址，保持不变。
  const absolute = /^https?:\/\//i.test(url)
    ? url
    : `${window.location.origin}${url.startsWith('/') ? '' : '/'}${url}`
  return withToken(absolute)
}

// 生成 @font-face 规则，供主文档与 EPUB iframe 注入
export function buildUserFontFaceCSS(fonts) {
  return (fonts || []).map((font) => `
    @font-face {
      font-family: "MoyueUserFont_${font.id}";
      src: url("${fontFileUrl(font)}");
      font-display: swap;
    }`).join('\n')
}

// 设置页/阅读器主文档的字体预览（EPUB iframe 内需自行把 CSS 放进 srcdoc）
export function applyUserFontFaces(fonts) {
  if (typeof document === 'undefined') return
  let style = document.getElementById(STYLE_ID)
  if (!style) {
    style = document.createElement('style')
    style.id = STYLE_ID
    document.head.appendChild(style)
  }
  style.textContent = buildUserFontFaceCSS(fonts)
}

export const fontApi = {
  list() {
    return axios.get(FONT_API).then((res) => res.data || [])
  },

  upload(file, name = '') {
    const formData = new FormData()
    formData.append('file', file)
    if (name) formData.append('name', name)
    if (Capacitor.isNativePlatform()) {
      return nativeUpload(FONT_API, formData, { Authorization: `Bearer ${getToken()}` }).then((res) => {
        if (!res || res.status < 200 || res.status >= 300) {
          const err = new Error('上传失败')
          err.response = { status: res?.status || 0, data: res?.data }
          throw err
        }
        return res.data
      })
    }
    return axios.post(FONT_API, formData, { headers: { 'Content-Type': 'multipart/form-data' } }).then((res) => res.data)
  },

  delete(id) {
    return axios.delete(`${FONT_API}/${id}`)
  }
}
