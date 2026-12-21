// 阅读偏好本地持久化工具（设置页与阅读器共享同一份配置）
// 注意：书架使用习惯属于账号级偏好，已改为服务端存储，见 utils/shelfPrefs.js
const KEY = 'reader_prefs_v1'

// 阅读器字体选项。值保持为可直接注入 CSS 的 font-family，三个入口（设置页 / EPUB / PDF）共用。
// 新增字体只需在这里追加一项，并同步补充下面的旧版键名映射（如有）。
export const READER_FONT_FAMILIES = {
  system: 'system-ui, -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif',
  song: '"Songti SC", "SimSun", serif',
  hei: '"Heiti SC", "SimHei", sans-serif',
  kai: '"Kaiti SC", "KaiTi", serif',
  fang: '"FangSong", "FangSong SC", serif',
  deng: '"DengXian", "Microsoft YaHei", sans-serif',
  sourceSerif: '"Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", serif',
  sourceSans: '"Noto Sans CJK SC", "Source Han Sans SC", "PingFang SC", sans-serif',
  englishSerif: 'Georgia, "Times New Roman", "Noto Serif", serif'
}

export const READER_FONT_OPTIONS = [
  { label: '系统默认', value: READER_FONT_FAMILIES.system },
  { label: '宋体', value: READER_FONT_FAMILIES.song },
  { label: '黑体', value: READER_FONT_FAMILIES.hei },
  { label: '楷体', value: READER_FONT_FAMILIES.kai },
  { label: '仿宋', value: READER_FONT_FAMILIES.fang },
  { label: '等线', value: READER_FONT_FAMILIES.deng },
  { label: '思源宋体', value: READER_FONT_FAMILIES.sourceSerif },
  { label: '思源黑体', value: READER_FONT_FAMILIES.sourceSans },
  { label: '英文衬线', value: READER_FONT_FAMILIES.englishSerif }
]

export const DEFAULT_FONT_FAMILY = READER_FONT_FAMILIES.system

// 旧版 foliFont / PDF 专用字体值 → 当前共享字体值，保证升级后选中项不丢失
export const LEGACY_FONT_MAP = {
  system: DEFAULT_FONT_FAMILY,
  song: READER_FONT_FAMILIES.song,
  hei: READER_FONT_FAMILIES.hei,
  kai: READER_FONT_FAMILIES.kai,
  serif: READER_FONT_FAMILIES.englishSerif,
  'system-ui, -apple-system, sans-serif': DEFAULT_FONT_FAMILY,
  'SimSun, serif': READER_FONT_FAMILIES.song,
  'SimHei, sans-serif': READER_FONT_FAMILIES.hei,
  'KaiTi, serif': READER_FONT_FAMILIES.kai
}

// 用户上传字体的 family 值形如 `"MoyueUserFont_12", serif`，由 api/font.js 生成。
// 这里只校验格式，字体是否仍存在由各页面拉取列表后决定。
const USER_FONT_VALUE_RE = /^"MoyueUserFont_(\d+)"(?:,\s*serif)?$/

export function isUserFontFamily(value) {
  return typeof value === 'string' && USER_FONT_VALUE_RE.test(value)
}

export function normalizeReaderFont(value) {
  if (!value) return DEFAULT_FONT_FAMILY
  const normalized = LEGACY_FONT_MAP[value] || value
  if (isUserFontFamily(normalized)) return normalized
  return READER_FONT_OPTIONS.some((f) => f.value === normalized) ? normalized : DEFAULT_FONT_FAMILY
}

export const DEFAULT_PREFS = {
  fontSize: 16,
  lineHeight: 1.8,
  pageMargin: 40,
  fontFamily: DEFAULT_FONT_FAMILY,
  theme: 'light',
  pdfTwoPage: false,
  pdfScale: 1.5,
  epubTwoPage: false
}

export function loadReaderPrefs() {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return { ...DEFAULT_PREFS }
    const merged = { ...DEFAULT_PREFS, ...JSON.parse(raw) }
    // 升级旧版字体值，避免设置页下拉框显示原始 CSS 字符串
    merged.fontFamily = normalizeReaderFont(merged.fontFamily)
    return merged
  } catch {
    return { ...DEFAULT_PREFS }
  }
}

export function saveReaderPrefs(prefs) {
  try {
    // 合并写入：部分阅读器只传入单个偏好字段，整体覆盖会丢失其它偏好
    const merged = { ...loadReaderPrefs(), ...prefs }
    if (Object.prototype.hasOwnProperty.call(prefs, 'fontFamily')) {
      merged.fontFamily = normalizeReaderFont(prefs.fontFamily)
    }
    localStorage.setItem(KEY, JSON.stringify(merged))
  } catch {
    /* 忽略存储异常 */
  }
}

export function resetReaderPrefs() {
  try {
    localStorage.removeItem(KEY)
  } catch {
    /* 忽略存储异常 */
  }
  return { ...DEFAULT_PREFS }
}
