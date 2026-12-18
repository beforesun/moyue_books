<template>
  <BaseDialog
    v-model="visible"
    title="版本更新"
    :subtitle="`${current.date} 发布`"
    icon="Histogram"
    width="520px"
    :close-on-click-modal="false"
  >
    <div class="rn-popup">
      <div class="rn-popup-hero">
        <span class="rn-popup-badge">已升级到 v{{ current.version }}</span>
        <p>本次更新带来了这些新功能与优化</p>
      </div>
      <ul class="rn-popup-list">
        <li v-for="(change, i) in current.changes" :key="i">
          <span class="rn-popup-dot"></span>
          <span>{{ change }}</span>
        </li>
      </ul>
      <p class="rn-popup-tip">更多历史版本说明可在「设置 → 版本升级」中查看</p>
    </div>
    <template #footer>
      <div class="rn-popup-footer">
        <el-button @click="goFullNotes">查看完整更新日志</el-button>
        <el-button type="primary" @click="visible = false">知道了</el-button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import BaseDialog from '@/components/BaseDialog.vue'
import {
  getCurrentRelease,
  markReleaseNotesSeen,
  releaseNotesPopup
} from '@/utils/releaseNotes'

const router = useRouter()
const current = getCurrentRelease() || { version: '', date: '', changes: [] }

// 无论点按钮、按 ESC 还是关闭图标，收起弹窗即记录当前版本已读
const visible = computed({
  get: () => releaseNotesPopup.visible,
  set: (value) => {
    if (!value) markReleaseNotesSeen()
    releaseNotesPopup.visible = value
  }
})

const goFullNotes = () => {
  visible.value = false
  router.push({ path: '/settings', query: { tab: 'releasenotes' } })
}
</script>

<style scoped>
.rn-popup-hero {
  padding: 16px 18px;
  margin-bottom: 16px;
  border-radius: 12px;
  background: linear-gradient(135deg, color-mix(in srgb, var(--app-primary) 14%, #eef2ff), color-mix(in srgb, var(--app-primary) 6%, #ecfeff));
}
.rn-popup-badge {
  display: inline-block;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
  color: var(--app-primary);
  background: #fff;
}
.rn-popup-hero p {
  margin: 10px 0 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.rn-popup-list {
  list-style: none;
  margin: 0;
  padding: 0 2px;
  display: flex;
  flex-direction: column;
  gap: 11px;
}
.rn-popup-list li {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  font-size: 14px;
  line-height: 1.6;
  color: var(--el-text-color-regular);
}
.rn-popup-dot {
  flex: none;
  width: 7px;
  height: 7px;
  margin-top: 8px;
  border-radius: 50%;
  background: var(--app-primary);
}
.rn-popup-tip {
  margin: 18px 0 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.rn-popup-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
</style>
