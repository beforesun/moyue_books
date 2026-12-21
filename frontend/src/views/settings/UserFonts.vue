<template>
  <div class="settings-section user-fonts">
    <div class="section-title">
      <el-icon><Files /></el-icon>
      <div>
        <h3>字体管理</h3>
        <p>上传自己的字体文件，在「阅读偏好」或阅读器内选择使用</p>
      </div>
    </div>

    <el-alert class="font-notice" type="info" :closable="false" show-icon>
      字体文件仅保存在当前账号的服务端目录，不会与其它账号共享。字体只影响其包含的字形：如果字体不含汉字，中文正文会回退到系统字体，只有英文、数字等字符会变化。删除字体后，已选择该字体的阅读偏好会自动恢复为系统默认。
    </el-alert>

    <div class="pref-group">
      <div class="pref-label">
        <span>我的字体</span>
        <span class="group-hint">{{ fonts.length }} / 20</span>
      </div>
      <div class="upload-row">
        <input
          ref="fileInput"
          type="file"
          accept=".ttf,.otf,.woff,.woff2"
          hidden
          @change="onFileChange"
        />
        <el-button type="primary" :loading="uploading" @click="fileInput?.click()">上传字体</el-button>
        <span class="upload-hint">支持 TTF / OTF / WOFF / WOFF2，单个文件不超过 20MB</span>
      </div>
    </div>

    <div v-if="loading" class="font-empty">正在加载字体列表…</div>
    <div v-else-if="!fonts.length" class="font-empty">还没有上传字体，点击上方按钮添加。</div>
    <div v-else class="font-list">
      <div
        v-for="font in fonts"
        :key="font.id"
        class="font-card"
        :class="{ active: isActive(font) }"
      >
        <div class="font-preview" :style="{ fontFamily: userFontFamily(font) }">Aa Bb 字体预览 笔墨书香 123</div>
        <div class="font-meta">
          <div class="font-name">{{ font.name }}</div>
          <div class="font-sub">{{ formatSize(font.size) }} · {{ formatDate(font.created_at) }}</div>
        </div>
        <div class="font-actions">
          <el-button size="small" :type="isActive(font) ? 'success' : 'primary'" @click="useFont(font)">
            {{ isActive(font) ? '使用中' : '设为阅读字体' }}
          </el-button>
          <el-button size="small" type="danger" plain @click="removeFont(font)">删除</el-button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Files } from '@element-plus/icons-vue'
import { fontApi, applyUserFontFaces, userFontFamily } from '@/api/font'
import { clearBookFontCache } from '@/utils/bookFont'
import { loadReaderPrefs, saveReaderPrefs, DEFAULT_FONT_FAMILY } from '@/utils/readerPrefs'

const fonts = ref([])
const loading = ref(false)
const uploading = ref(false)
const fileInput = ref(null)
const currentFamily = ref(loadReaderPrefs().fontFamily)

const errorText = (err) => err?.response?.data?.error || err?.message || '操作失败'

const reload = async () => {
  loading.value = true
  try {
    fonts.value = await fontApi.list()
    applyUserFontFaces(fonts.value)
    currentFamily.value = loadReaderPrefs().fontFamily
  } catch (err) {
    ElMessage.error('加载字体列表失败：' + errorText(err))
  } finally {
    loading.value = false
  }
}

onMounted(reload)

const isActive = (font) => currentFamily.value === userFontFamily(font)

const formatSize = (size) => {
  if (!size) return '0 KB'
  return size >= 1024 * 1024 ? (size / 1024 / 1024).toFixed(1) + ' MB' : Math.ceil(size / 1024) + ' KB'
}

const formatDate = (value) => {
  if (!value) return ''
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString()
}

const onFileChange = async (event) => {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  if (file.size > 20 * 1024 * 1024) {
    ElMessage.error('字体文件不能超过 20MB')
    return
  }
  uploading.value = true
  try {
    await fontApi.upload(file)
    ElMessage.success('字体上传成功')
    await reload()
  } catch (err) {
    ElMessage.error('上传失败：' + errorText(err))
  } finally {
    uploading.value = false
  }
}

const useFont = (font) => {
  saveReaderPrefs({ fontFamily: userFontFamily(font) })
  currentFamily.value = loadReaderPrefs().fontFamily
  ElMessage.success(`已将「${font.name}」设为阅读字体`)
}

const removeFont = async (font) => {
  try {
    await ElMessageBox.confirm(`确定删除字体「${font.name}」吗？`, '删除字体', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消'
    })
  } catch {
    return
  }
  try {
    await fontApi.delete(font.id)
    clearBookFontCache()
    if (isActive(font)) {
      saveReaderPrefs({ fontFamily: DEFAULT_FONT_FAMILY })
      currentFamily.value = DEFAULT_FONT_FAMILY
    }
    ElMessage.success('字体已删除')
    await reload()
  } catch (err) {
    ElMessage.error('删除失败：' + errorText(err))
  }
}
</script>

<style scoped>
.section-title {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 24px;
}
.section-title > .el-icon {
  font-size: 26px;
  color: var(--el-color-primary);
  background: color-mix(in srgb, var(--app-primary) 12%, transparent);
  padding: 10px;
  border-radius: 12px;
}
.section-title h3 {
  margin: 0;
  font-size: 18px;
}
.section-title p {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.font-notice {
  margin-bottom: 24px;
}

.pref-group {
  margin-bottom: 22px;
}
.pref-label {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
  font-size: 14px;
  font-weight: 500;
}
.group-hint,
.upload-hint {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.upload-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.font-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 14px;
}
.font-card {
  border: 2px solid var(--el-border-color-lighter);
  border-radius: 14px;
  padding: 16px;
  transition: all 0.2s;
}
.font-card:hover {
  border-color: var(--el-color-primary-light-5);
}
.font-card.active {
  border-color: var(--el-color-primary);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--app-primary) 12%, transparent);
}
.font-preview {
  font-size: 22px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  margin-bottom: 14px;
}
.font-name {
  font-size: 14px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.font-sub {
  margin-top: 3px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.font-actions {
  display: flex;
  gap: 8px;
  margin-top: 14px;
}
.font-empty {
  padding: 36px 12px;
  text-align: center;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  background: var(--el-fill-color-light);
  border-radius: 12px;
}
</style>
