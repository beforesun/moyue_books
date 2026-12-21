<template>
  <div class="settings-section guide-section">
    <div class="section-title">
      <el-icon><QuestionFilled /></el-icon>
      <div>
        <h3>使用说明</h3>
        <p>从导入图书到沉浸阅读，快速了解墨阅的常用功能</p>
      </div>
    </div>

    <!-- 快速开始 -->
    <div class="guide-hero">
      <div class="guide-hero-icon"><el-icon><MagicStick /></el-icon></div>
      <div class="guide-hero-text">
        <h4>三步开始阅读</h4>
        <p>导入图书 → 整理书架 → 打开阅读器。进度自动保存，换设备也能接着读。</p>
      </div>
      <div class="guide-hero-steps">
        <span class="guide-hero-step"><b>1</b> 导入</span>
        <el-icon class="guide-hero-arrow"><ArrowRight /></el-icon>
        <span class="guide-hero-step"><b>2</b> 整理</span>
        <el-icon class="guide-hero-arrow"><ArrowRight /></el-icon>
        <span class="guide-hero-step"><b>3</b> 阅读</span>
      </div>
    </div>

    <!-- 功能指引 -->
    <div class="guide-grid">
      <div v-for="(item, idx) in guides" :key="item.title" class="guide-card">
        <div class="guide-card-head">
          <div class="guide-icon" :style="{ background: item.gradient }">
            <el-icon><component :is="item.icon" /></el-icon>
          </div>
          <div class="guide-card-title">
            <h4>{{ item.title }}</h4>
            <span>STEP {{ String(idx + 1).padStart(2, '0') }}</span>
          </div>
        </div>
        <p class="guide-desc">{{ item.desc }}</p>
        <ol class="guide-steps">
          <li v-for="(step, i) in item.steps" :key="i">{{ step }}</li>
        </ol>
      </div>
    </div>

    <!-- 常见问题 -->
    <div class="guide-faq">
      <div class="guide-faq-title"><el-icon><InfoFilled /></el-icon><span>常见问题</span></div>
      <div class="guide-faq-grid">
        <div v-for="(faq, i) in faqs" :key="i" class="guide-faq-item">
          <div class="guide-faq-q"><el-icon><QuestionFilled /></el-icon>{{ faq.q }}</div>
          <p class="guide-faq-a">{{ faq.a }}</p>
        </div>
      </div>
    </div>

    <div class="guide-foot">
      还有其他疑问？可前往「设置 → 问题反馈」加入交流群或提交反馈。
    </div>
  </div>
</template>

<script setup>
import {
  QuestionFilled, MagicStick, ArrowRight, UploadFilled, Reading, Notebook,
  Headset, Star, TrendCharts, EditPen, Setting, InfoFilled
} from '@element-plus/icons-vue'

const guides = [
  {
    title: '导入图书',
    icon: 'UploadFilled',
    gradient: 'linear-gradient(135deg, #3b82f6, #2563eb)',
    desc: '把本地电子书放进墨阅，元数据自动识别。',
    steps: [
      '进入左侧「媒体库」，切换到「导入」标签。',
      '拖拽文件到上传区，或点击选择文件，支持批量导入。',
      '自动提取书名、作者、出版社、ISBN 等信息；TXT / MD 会自动转为 EPUB 并按标题分章。'
    ]
  },
  {
    title: '整理书架',
    icon: 'Reading',
    gradient: 'linear-gradient(135deg, #8b5cf6, #6d28d9)',
    desc: '网格 / 列表自由切换，快速找到想读的书。',
    steps: [
      '在「书架」查看全部藏书，可切换网格与列表视图。',
      '顶部搜索栏按书名或作者筛选，支持按时间与书名排序。',
      '用「分类管理」自定义分类，用「收藏夹」收藏喜欢的书。'
    ]
  },
  {
    title: '在线阅读',
    icon: 'Notebook',
    gradient: 'linear-gradient(135deg, #06b6d4, #0891b2)',
    desc: 'EPUB / PDF 等格式均可在线阅读，体验接近纸质书。',
    steps: [
      '点击图书卡片进入阅读器，点击屏幕左右边缘或按 ← → 翻页。',
      '打开「目录」跳转章节，在「设置」调整字体、字号、行距与主题。',
      '选中文字可划线、批注；退出时自动保存当前章节与百分比进度。'
    ]
  },
  {
    title: '有声书',
    icon: 'Headset',
    gradient: 'linear-gradient(135deg, #f59e0b, #d97706)',
    desc: '把文字变成声音，做家务时也能“读”完一本书。',
    steps: [
      '进入「有声书」，选择书籍与章节生成音频。',
      '在「设置 → 语音合成」选择引擎与音色；支持 Edge、讯飞、DeepSeek 等。',
      '生成后可在底部全局播放器后台播放，切换页面也不中断。'
    ]
  },
  {
    title: '阅读统计',
    icon: 'TrendCharts',
    gradient: 'linear-gradient(135deg, #10b981, #059669)',
    desc: '用数据记录你的阅读习惯与成果。',
    steps: [
      '在「阅读统计」查看藏书总数、正在阅读、已读完与总页数。',
      '了解每月阅读趋势，给自己设一个小目标。',
      '统计数据随阅读进度自动更新，无需手动维护。'
    ]
  },
  {
    title: '读后感',
    icon: 'EditPen',
    gradient: 'linear-gradient(135deg, #6366f1, #4f46e5)',
    desc: '把想法写下来，让每一次阅读都有回响。',
    steps: [
      '在「读后感」新建笔记，记录书名、评分与感想。',
      '支持富文本编辑，可插入划线内容作为引用。',
      '随时回看与检索，沉淀自己的阅读书单。'
    ]
  },
  {
    title: '个性化设置',
    icon: 'Setting',
    gradient: 'linear-gradient(135deg, #64748b, #475569)',
    desc: '按你的喜好打造专属阅读空间。',
    steps: [
      '「外观设置」：更换主题色、站点名称与图标。',
      '「阅读偏好 / 字体管理」：设置默认排版，上传并使用自有字体。',
      '「账号安全」：修改昵称与密码，保障数据安全。'
    ]
  }
]

const faqs = [
  {
    q: '支持哪些电子书格式？',
    a: '支持 EPUB、KEPUB、MOBI、AZW3、AZW、PDF、CBZ、CBR、M4B、MP3，以及 TXT / Markdown（后两者会自动转为 EPUB 分章节）。'
  },
  {
    q: '阅读进度会丢失吗？',
    a: '不会。阅读进度保存在服务端，按账号同步；换浏览器或设备登录后仍可接着上次的章节与位置继续阅读。'
  },
  {
    q: '语音合成引擎怎么选？',
    a: 'Edge TTS 免费且默认可用；讯飞、DeepSeek 为按量计费，需在「设置 → 语音合成」填写密钥。手机端还可选择「浏览器离线」朗读。'
  },
  {
    q: '手机上怎么用？',
    a: '手机浏览器直接访问同一地址即可，底部 Tab 栏提供书架、有声书、收藏夹与「我的」入口；安卓端可在设置中配置服务器地址后连接。'
  }
]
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

/* ===== 快速开始 ===== */
.guide-hero {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
  padding: 20px 22px;
  margin-bottom: 18px;
  border-radius: 16px;
  border: 1px solid color-mix(in srgb, var(--app-primary) 22%, transparent);
  background: linear-gradient(135deg, color-mix(in srgb, var(--app-primary) 12%, transparent), rgba(34, 211, 238, 0.08));
}
.guide-hero-icon {
  flex: none;
  width: 48px;
  height: 48px;
  border-radius: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 24px;
  color: #fff;
  background: var(--app-gradient);
  box-shadow: 0 8px 20px color-mix(in srgb, var(--app-primary) 30%, transparent);
}
.guide-hero-text {
  flex: 1;
  min-width: 200px;
}
.guide-hero-text h4 {
  margin: 0 0 4px;
  font-size: 16px;
}
.guide-hero-text p {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
  line-height: 1.5;
}
.guide-hero-steps {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
}
.guide-hero-step {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 7px 12px;
  border-radius: 10px;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-primary);
  background: var(--el-bg-color);
  box-shadow: 0 2px 10px rgba(31, 38, 135, 0.06);
}
.guide-hero-step b {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  color: #fff;
  background: var(--app-gradient);
}
.guide-hero-arrow {
  font-size: 12px;
  color: var(--el-text-color-placeholder);
}

/* ===== 功能指引卡片 ===== */
.guide-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 16px;
}
.guide-card {
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 16px;
  background: var(--el-bg-color);
  box-shadow: 0 8px 24px rgba(31, 38, 135, 0.06);
  padding: 18px 20px;
  transition: transform 0.2s ease, box-shadow 0.2s ease;
}
.guide-card:hover {
  transform: translateY(-3px);
  box-shadow: 0 14px 32px rgba(31, 38, 135, 0.12);
}
.guide-card-head {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}
.guide-icon {
  flex: none;
  width: 44px;
  height: 44px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 21px;
  color: #fff;
}
.guide-card-title {
  min-width: 0;
}
.guide-card-title h4 {
  margin: 0;
  font-size: 15px;
}
.guide-card-title span {
  font-size: 10px;
  letter-spacing: 1px;
  color: var(--el-text-color-placeholder);
}
.guide-desc {
  margin: 0 0 12px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
  line-height: 1.5;
}
.guide-steps {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.guide-steps li {
  font-size: 13px;
  color: var(--el-text-color-regular);
  line-height: 1.6;
}
.guide-steps li::marker {
  color: var(--app-primary);
  font-weight: 700;
}

/* ===== 常见问题 ===== */
.guide-faq {
  margin-top: 18px;
  padding: 18px 20px;
  border-radius: 16px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  box-shadow: 0 8px 24px rgba(31, 38, 135, 0.06);
}
.guide-faq-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 700;
  margin-bottom: 14px;
}
.guide-faq-title .el-icon {
  color: var(--app-primary);
  font-size: 18px;
}
.guide-faq-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 14px 24px;
}
.guide-faq-q {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.guide-faq-q .el-icon {
  color: var(--app-primary);
  flex: none;
}
.guide-faq-a {
  margin: 6px 0 0 22px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1.65;
}
.guide-foot {
  margin-top: 16px;
  text-align: center;
  font-size: 12px;
  color: var(--el-text-color-placeholder);
}

@media (max-width: 768px) {
  .guide-hero-steps {
    width: 100%;
  }
  .guide-card {
    padding: 16px;
  }
  .guide-faq {
    padding: 16px;
  }
}
</style>
