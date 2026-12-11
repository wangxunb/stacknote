<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import DOMPurify from 'dompurify'
import { ArrowLeft, ArrowRight, Check, CheckCircle2, ChevronLeft, ChevronRight, Clock3, Download, Eye, FileArchive, Heart, Link2, LoaderCircle, MessageCircle, Send, ShieldCheck, UserRound, X } from 'lucide-vue-next'
import SiteHeader from '../components/SiteHeader.vue'
import SiteFooter from '../components/SiteFooter.vue'
import InkText from '../components/InkText.vue'
import TutorialCard from '../components/TutorialCard.vue'
import { ApiError, publicApi } from '../lib/client'
import type { Attachment, CommentItem, TutorialDetail, TutorialSummary } from '../lib/api'
import { categoryMark, formatBytes, formatCount, formatDate, formatDateTime, initials } from '../lib/format'
import { setSEO } from '../lib/seo'

const route = useRoute()
const detail = ref<TutorialDetail | null>(null)
const related = ref<TutorialSummary[]>([])
const comments = ref<CommentItem[]>([])
const commentTotal = ref(0)
const commentParentTotal = ref(0)
const commentPage = ref(1)
const commentPerPage = 8
const commentPageCount = computed(() => Math.max(1, Math.ceil(commentParentTotal.value / commentPerPage)))
// 视频网站式页码：总页数少时全部平铺，多时以当前页为中心、首末页常驻、间隔折叠为省略号
const commentPages = computed<(number | '…')[]>(() => {
  const total = commentPageCount.value
  const current = commentPage.value
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1)
  const chosen = new Set<number>([1, total, current - 1, current, current + 1])
  if (current <= 3) [2, 3, 4].forEach((p) => chosen.add(p))
  if (current >= total - 2) [total - 3, total - 2, total - 1].forEach((p) => chosen.add(p))
  const sorted = [...chosen].filter((p) => p >= 1 && p <= total).sort((a, b) => a - b)
  const result: (number | '…')[] = []
  let prev = 0
  for (const p of sorted) {
    if (p - prev > 1) result.push('…')
    result.push(p)
    prev = p
  }
  return result
})
const commentsError = ref('')
const commentsLoading = ref(false)
const loading = ref(true)
const errorMessage = ref('')
const errorStatus = ref(0)
const contentHtml = ref('')
const toc = ref<{ id: string; label: string; level: 1 | 2 }[]>([])
const activeSection = ref('')
const copied = ref(false)
const lightboxSrc = ref('')
const lightboxAlt = ref('')
const lightboxClose = ref<HTMLButtonElement>()
const submitted = ref(false)
const submitting = ref(false)
const liking = ref(false)
const downloadingID = ref(0)
const progress = ref(0)
const toast = ref('')
const replyTo = ref<CommentItem | null>(null)
const articleBody = ref<HTMLElement>()
const commentContent = ref('')
const commentInput = ref<HTMLTextAreaElement>()
let toastTimer: ReturnType<typeof setTimeout> | undefined
let copyTimer: ReturnType<typeof setTimeout> | undefined
let controller: AbortController | undefined
const commentForm = reactive({ nickname: '', qq: '', website: '' })

const topLevelComments = computed(() => comments.value.filter((item) => !item.parent_id))
const repliesFor = (id: number) => comments.value.filter((item) => item.parent_id === id)

const loadCommentsPage = async () => {
  const id = Number(route.params.id)
  if (!Number.isFinite(id) || id <= 0) return
  commentsLoading.value = true
  commentsError.value = ''
  try {
    const data = await publicApi.comments(id, commentPage.value, commentPerPage)
    comments.value = data.items
    commentTotal.value = data.total
    commentParentTotal.value = data.parent_total
  } catch (requestError) {
    if ((requestError as Error).name !== 'AbortError') {
      commentsError.value = '评论区暂时无法加载，请稍后重试'
    }
  } finally {
    commentsLoading.value = false
  }
}

const gotoCommentPage = async (page: number) => {
  if (page < 1 || page > commentPageCount.value || page === commentPage.value || commentsLoading.value) return
  commentPage.value = page
  document.querySelector('#comments')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  await loadCommentsPage()
}
const coverMark = computed(() => detail.value ? categoryMark(detail.value.category.name) : '')
const qqHint = computed(() => /^[1-9][0-9]{4,10}$/.test(commentForm.qq.trim()))

const notify = (message: string) => {
  toast.value = message
  if (toastTimer) clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toast.value = '' }, 3000)
}

const load = async () => {
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  errorMessage.value = ''
  errorStatus.value = 0
  detail.value = null
  comments.value = []
  commentPage.value = 1
  commentParentTotal.value = 0
  contentHtml.value = ''
  toc.value = []
  submitted.value = false
  replyTo.value = null
  commentContent.value = ''
  const id = Number(route.params.id)
  if (!Number.isInteger(id) || id <= 0) {
    errorStatus.value = 404
    errorMessage.value = '教程编号无效'
    loading.value = false
    return
  }
  try {
    const tutorial = await publicApi.tutorial(id, current.signal)
    if (controller !== current) return
    detail.value = tutorial
    contentHtml.value = DOMPurify.sanitize(tutorial.content_html, {
      USE_PROFILES: { html: true },
      FORBID_TAGS: ['style', 'form', 'input', 'textarea', 'button', 'iframe'],
      FORBID_ATTR: ['style'],
    })
    setSEO({
      title: `${tutorial.title} · 栈引`,
      description: tutorial.summary,
      image: tutorial.cover_url || undefined,
    })
    loading.value = false
    commentsError.value = ''
    try {
      const [commentData, relatedData] = await Promise.all([
        publicApi.comments(id, commentPage.value, commentPerPage, current.signal),
        publicApi.tutorials({ page_size: 4, sort: 'latest' }, current.signal),
      ])
      if (controller !== current) return
      comments.value = commentData.items
      commentTotal.value = commentData.total
      commentParentTotal.value = commentData.parent_total
      related.value = relatedData.items.filter((item) => item.id !== id).slice(0, 3)
    } catch (sideError) {
      if ((sideError as Error).name !== 'AbortError') {
        commentsError.value = '评论区暂时无法加载，正文仍可正常阅读'
      }
    }
  } catch (error) {
    if ((error as Error).name === 'AbortError') return
    if (controller !== current) return
    if (error instanceof ApiError) {
      errorStatus.value = error.status
      errorMessage.value = error.message
    } else {
      errorMessage.value = '教程加载失败，请稍后重试'
    }
    setSEO({
      title: '教程暂时无法访问 · 栈引',
      description: '请求的教程不存在或暂时无法访问。',
      robots: 'noindex,nofollow',
    })
  } finally {
    // 只有当前请求可以复位 loading，否则切换教程时旧请求会把新请求的加载态提前关掉。
    if (controller === current) loading.value = false
  }
}

const setupArticle = () => {
  if (!articleBody.value) return
  // 目录是否显示只看开关；每一项的层级完全由作者在后台「本篇目录」里指定，
  // 不再按 h2/h3/h4 自动分级。toc_items 的 index 是标题在正文全部
  // h2/h3/h4 中按文档顺序的序号（与后端 HeadingLevel 的顺序一致）。
  const visible = detail.value?.toc_depth !== 0
  const headings = Array.from(articleBody.value.querySelectorAll<HTMLHeadingElement>('h2, h3, h4'))
  const byIndex = new Map((detail.value?.toc_items ?? []).map((item) => [item.index, item.level]))
  const items: { id: string; label: string; level: 1 | 2 }[] = []
  headings.forEach((heading, index) => {
    const level = byIndex.get(index)
    if (!level) return
    const label = heading.textContent?.trim() ?? ''
    if (!label) return
    const id = heading.id || `section-${index + 1}`
    heading.id = id
    items.push({ id, label, level: level === 2 ? 2 : 1 })
  })
  toc.value = visible ? items : []
  if (!visible || !items.length) return
  activeSection.value = items[0].id
  setupTocTracking(items.map((item) => item.id))
  articleBody.value.querySelectorAll<HTMLPreElement>('pre').forEach((pre) => {
    if (pre.parentElement?.classList.contains('inline-code-block')) return
    const wrapper = document.createElement('div')
    wrapper.className = 'inline-code-block'
    pre.parentNode?.insertBefore(wrapper, pre)
    wrapper.appendChild(pre)
    const button = document.createElement('button')
    button.type = 'button'
    button.className = 'inline-code-copy'
    button.textContent = '复制'
    wrapper.appendChild(button)
  })
}

// 当前章节改用「按滚动位置直接计算」，不再用 IntersectionObserver。
//
// 为什么放弃观察器：原来的 rootMargin '-15% 0px -70% 0px' 把检测带压缩成
// 视口高度 15% 的一条窄带。快速滚动（滚轮连滑、触控板惯性）时标题会整段
// 穿过这条带，浏览器来不及产生 isIntersecting 的采样帧，回调被跳过——
// 实测 20 个目录项快速滚动全程高亮一次都没更新，随后又被集中补发，
// 视觉上就是从第 1 章突然跳到后面，也就是「乱跳」。
//
// 按位置计算没有时序依赖：每一帧拿各标题的实际纵坐标，取「已经滚过
// 视口上方参考线」的最后一个标题，结果永远和当前位置一致。
const TOC_READLINE = 0.18   // 参考线在视口高度的 18% 处
const tocHeadings: { id: string; el: HTMLElement }[] = []
let tocRafPending = false

// 点击目录跳转期间锁定高亮。平滑滚动会让页面依次经过沿途所有标题，
// 位置计算会如实地把高亮一项项带过去——这正是「点了最后一项却闪一路」的根源。
// 锁定期间保持点击的目标不动，滚动结束后再交还给位置计算。
let tocLockTarget: string | null = null
let tocLockTimer: ReturnType<typeof setTimeout> | undefined
// 锁定期间产生的滚动不算「用户主动滚动」，滚动结束后也不立刻重算，
// 否则目标标题停在参考线下方几像素时，高亮会被退回到上一个章节。
let tocIgnoreScrollUntil = 0
const releaseTocLock = () => {
  tocLockTarget = null
  if (tocLockTimer) { clearTimeout(tocLockTimer); tocLockTimer = undefined }
}

const updateActiveSection = () => {
  if (!tocHeadings.length) return
  if (tocLockTarget) {
    // 锁定期间只维持目标项，不做位置推算
    if (activeSection.value !== tocLockTarget) activeSection.value = tocLockTarget
    return
  }
  // 刚点完目录、滚动刚停下：忽略一小段时间的位置重算，
  // 让用户看到的就是他点击的那一项，直到他自己再滚动。
  if (performance.now() < tocIgnoreScrollUntil) return
  const readline = window.innerHeight * TOC_READLINE
  let current = tocHeadings[0]
  for (const item of tocHeadings) {
    if (item.el.getBoundingClientRect().top <= readline) {
      current = item
    } else {
      break
    }
  }
  if (activeSection.value !== current.id) activeSection.value = current.id
}

// 滚动事件里只置位，真正的计算放到 requestAnimationFrame，
// 避免高频滚动时每帧都做一次全量 layout 读取。
const requestTocUpdate = () => {
  if (tocRafPending) return
  tocRafPending = true
  requestAnimationFrame(() => {
    tocRafPending = false
    updateActiveSection()
  })
}

const setupTocTracking = (ids: string[]) => {
  tocHeadings.length = 0
  ids.forEach((id) => {
    const el = document.getElementById(id)
    if (el) tocHeadings.push({ id, el })
  })
  updateActiveSection()
}

const copyText = async (text: string): Promise<boolean> => {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const input = document.createElement('textarea')
    input.value = text
    document.body.appendChild(input)
    input.select()
    const copiedOK = document.execCommand('copy')
    input.remove()
    return copiedOK
  }
}

const share = async () => {
  const ok = await copyText(window.location.href)
  if (!ok) {
    notify('浏览器未允许自动复制，请从地址栏手动复制链接')
    return
  }
  copied.value = true
  notify('教程链接已复制，可以直接粘贴分享')
  if (copyTimer) clearTimeout(copyTimer)
  copyTimer = setTimeout(() => { copied.value = false }, 2500)
}

const toggleLike = async () => {
  if (!detail.value || liking.value) return
  liking.value = true
  try {
    const result = await publicApi.toggleLike(detail.value.id)
    detail.value.liked = result.liked
    detail.value.likes = result.likes
  } catch (error) {
    notify(error instanceof ApiError ? error.message : '操作失败，请稍后重试')
  } finally {
    liking.value = false
  }
}

const startReply = (comment: CommentItem) => {
  replyTo.value = comment
  nextTick(() => commentInput.value?.focus())
}

const cancelReply = () => {
  replyTo.value = null
}

const submitComment = async () => {
  if (!detail.value || submitting.value) return
  const content = commentContent.value.trim()
  if (content.length < 2) {
    notify('评论至少需要 2 个字符')
    return
  }
  if (commentForm.qq && !/^[1-9][0-9]{4,10}$/.test(commentForm.qq.trim())) {
    notify('QQ 号格式不正确')
    return
  }
  submitting.value = true
  try {
    await publicApi.createComment(detail.value.id, {
      content,
      nickname: commentForm.nickname.trim(),
      qq: commentForm.qq.trim(),
      parent_id: replyTo.value?.id ?? null,
      website: commentForm.website,
    })
    submitted.value = true
    commentContent.value = ''
    commentForm.website = ''
    replyTo.value = null
    notify('评论已提交，管理员审核后公开展示')
  } catch (error) {
    notify(error instanceof ApiError ? error.message : '评论提交失败，请稍后重试')
  } finally {
    submitting.value = false
  }
}

const downloadAttachment = async (attachment: Attachment) => {
  if (downloadingID.value) return
  downloadingID.value = attachment.id
  const url = publicApi.attachmentURL(attachment.id)
  try {
    // 先用 HEAD 探测：文件被删除或教程转为草稿时服务端返回 JSON 错误，
    // 直接跳转会把读者整页带到 JSON 错误页，丢失阅读位置。
    const response = await fetch(url, { method: 'HEAD', credentials: 'include' })
    if (!response.ok) {
      let message = '附件暂时无法下载，请稍后重试'
      if (response.headers.get('Content-Type')?.includes('application/json')) {
        const payload = await response.json().catch(() => null)
        message = payload?.error?.message ?? message
      }
      notify(message)
      return
    }
    // 探测通过后再用隐藏 iframe 触发下载：响应带 Content-Disposition: attachment，
    // 浏览器不会离开当前页面，失败时读者也不会丢掉阅读位置。
    const frame = document.createElement('iframe')
    frame.style.display = 'none'
    frame.src = url
    document.body.appendChild(frame)
    setTimeout(() => frame.remove(), 60000)
    attachment.downloads += 1
  } catch {
    notify('附件下载失败，请检查网络后重试')
  } finally {
    downloadingID.value = 0
  }
}

const scrollToSection = (id: string) => {
  // 立刻高亮目标并锁定，避免平滑滚动过程中高亮跟着沿途标题乱跳。
  tocLockTarget = id
  activeSection.value = id
  if (tocLockTimer) clearTimeout(tocLockTimer)

  // 滚动落定后释放锁定。注意：scrollend 触发的那一刻目标标题可能刚好停在
  // 参考线下方几像素，若立即按位置重算会把高亮退回到上一个章节。
  // 因此释放后再做一次位置校正——只有「鼠标已经静止、目标确实不在参考线
  // 上方」时才允许改，否则保留点击的目标。
  const finish = () => {
    if (!tocLockTarget) return
    releaseTocLock()
    // 保留点击的目标，并忽略紧接着的滚动残量；等用户自己再滚动时才接管。
    activeSection.value = id
    tocIgnoreScrollUntil = performance.now() + 300
  }
  // scrollend 在部分浏览器不可用，用超时兜底（覆盖一次平滑滚动）。
  tocLockTimer = setTimeout(finish, 1000)
  window.addEventListener('scrollend', finish, { once: true })
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

const openLightbox = (source: string, alt: string) => {
  lightboxSrc.value = source
  lightboxAlt.value = alt
  document.body.style.overflow = 'hidden'
  nextTick(() => lightboxClose.value?.focus())
}
const closeLightbox = () => {
  lightboxSrc.value = ''
  lightboxAlt.value = ''
  document.body.style.overflow = ''
}

const onArticleClick = async (event: MouseEvent) => {
  const target = event.target as HTMLElement
  if (target.tagName === 'IMG') {
    const image = target as HTMLImageElement
    openLightbox(image.currentSrc || image.src, image.alt || '教程图片')
    return
  }
  const copyButton = target.closest<HTMLButtonElement>('.inline-code-copy')
  if (copyButton) {
    const code = copyButton.closest('.inline-code-block')?.querySelector('code')?.textContent ?? ''
    const copiedOK = await copyText(code)
    if (!copiedOK) {
      notify('复制失败，请手动选择代码')
      return
    }
    copyButton.textContent = '已复制'
    notify('代码已复制')
    setTimeout(() => { if (copyButton.isConnected) copyButton.textContent = '复制' }, 2500)
  }
}

const onScroll = () => {
  const height = document.documentElement.scrollHeight - window.innerHeight
  progress.value = height > 0 ? Math.min(100, (window.scrollY / height) * 100) : 0
  requestTocUpdate()
}
const onKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && lightboxSrc.value) closeLightbox()
}

watch(() => route.params.id, () => void load(), { immediate: true })
watch([loading, contentHtml], async ([isLoading, html]) => {
  if (isLoading || !html) {
    toc.value = []
    return
  }
  await nextTick()
  setupArticle()
}, { flush: 'post' })
const onResize = () => requestTocUpdate()
onMounted(() => {
  window.addEventListener('scroll', onScroll, { passive: true })
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('resize', onResize)
})
onUnmounted(() => {
  controller?.abort()
  tocHeadings.length = 0
  releaseTocLock()
  window.removeEventListener('scroll', onScroll)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('resize', onResize)
  document.body.style.overflow = ''
  if (toastTimer) clearTimeout(toastTimer)
  if (copyTimer) clearTimeout(copyTimer)
})
</script>

<template>
  <div class="site-page article-page">
    <div v-if="detail" class="reading-progress" :style="{ width: `${progress}%` }"></div>
    <SiteHeader />
    <main>
      <div v-if="loading" class="article-local-skeleton page-shell">
        <i class="skeleton-block"></i><i class="skeleton-block"></i><i class="skeleton-block"></i><i class="skeleton-block"></i>
      </div>
      <div v-else-if="errorMessage" class="article-error page-shell">
        <span>{{ errorStatus === 404 ? '404 / NOT FOUND' : 'LOAD FAILED' }}</span>
        <h1>{{ errorStatus === 404 ? '这篇教程不存在，或还没有发布' : '教程暂时无法加载' }}</h1>
        <p>{{ errorMessage }}</p>
        <RouterLink class="button button-primary" to="/">返回教程库</RouterLink>
      </div>
      <template v-else-if="detail">
        <div class="article-breadcrumb page-shell">
          <RouterLink to="/"><ArrowLeft :size="15" />教程库</RouterLink><ChevronRight :size="14" /><span>{{ detail.category.name }}</span><ChevronRight :size="14" /><span>正文</span>
        </div>
        <article>
          <header class="article-header page-shell">
            <div class="article-labels"><span>{{ detail.category.name }}</span><span v-for="tag in detail.tags.slice(0, 3)" :key="tag.id">{{ tag.name }}</span></div>
            <InkText tag="h1" :key="detail.id" :text="detail.title" />
            <p>{{ detail.summary }}</p>
            <div class="article-byline">
              <div class="author-avatar">栈</div>
              <div><strong>{{ detail.author_name || '栈引编辑部' }}</strong><span>持续验证 · 定期更新</span></div>
              <div class="article-meta"><span><Clock3 :size="15" />更新于 {{ formatDate(detail.published_at || detail.updated_at) }}</span><span><Eye :size="15" />{{ formatCount(detail.views) }} 次阅读</span><span>{{ detail.read_time }} 分钟读完</span></div>
            </div>
          </header>

          <div class="article-hero-cover page-shell" :class="{ 'has-cover-photo': detail.cover_url }">
            <img v-if="detail.cover_url" class="article-cover-photo" :src="detail.cover_url" :alt="`${detail.title}封面`" />
            <template v-else>
              <div class="article-cover-code">GUIDE / {{ String(detail.id).padStart(3, '0') }}</div>
              <div class="article-cover-title">{{ coverMark }}<span>实用操作指南</span></div>
              <div class="article-cover-grid" aria-hidden="true"><i v-for="n in 12" :key="n"></i></div>
              <div class="article-cover-footer">STACKNOTE EDITORIAL <span>READ · PRACTICE · VERIFY</span></div>
            </template>
          </div>

          <div class="article-layout page-shell" :class="{ 'without-toc': !toc.length }">
            <aside v-if="toc.length" class="article-toc">
              <div class="toc-title">本篇目录 <span>CONTENTS</span></div>
              <nav>
                <button v-for="(item, index) in toc" :key="item.id" type="button" :class="{ active: activeSection === item.id, 'toc-sub': item.level === 2 }" @click="scrollToSection(item.id)"><small>{{ item.level === 2 ? '·' : String(index + 1).padStart(2, '0') }}</small>{{ item.label }}</button>
              </nav>
              <div class="toc-progress"><span :style="{ width: `${Math.max(8, progress)}%` }"></span></div>
              <div class="toc-help">遇到问题？<a href="#comments">在评论区描述具体步骤</a></div>
            </aside>

            <div class="article-content">
              <div ref="articleBody" class="article-body" @click="onArticleClick" v-html="contentHtml"></div>

              <div v-if="detail.attachments.length" class="attachment-list-public">
                <div v-for="attachment in detail.attachments" :key="attachment.id" class="attachment-card">
                  <div class="attachment-icon"><FileArchive :size="26" /></div>
                  <div><span>本篇附件</span><strong>{{ attachment.name }}</strong><small>{{ formatBytes(attachment.size_bytes) }} · 已下载 {{ attachment.downloads }} 次</small></div>
                  <button type="button" :disabled="downloadingID === attachment.id" @click="downloadAttachment(attachment)"><LoaderCircle v-if="downloadingID === attachment.id" class="spin" :size="18" /><Download v-else :size="18" />{{ downloadingID === attachment.id ? '准备中' : '下载附件' }}</button>
                </div>
              </div>

              <div class="article-feedback">
                <div><strong>这篇教程对你有帮助吗？</strong><span>你的反馈会帮助后续读者找到好内容。</span></div>
                <button type="button" :class="{ liked: detail.liked }" :disabled="liking" @click="toggleLike"><Heart :size="20" :fill="detail.liked ? 'currentColor' : 'none'" />{{ detail.liked ? '已点赞' : '有帮助' }} · {{ detail.likes }}</button>
                <button type="button" @click="share"><Check v-if="copied" class="copy-check" :size="18" /><Link2 v-else :size="18" />{{ copied ? '已复制' : '分享教程' }}</button>
              </div>
            </div>
          </div>
        </article>

        <section class="comments-section page-shell" id="comments">
          <div class="section-heading compact-heading"><div><span class="section-number">讨论区 / {{ commentTotal }} 条公开评论</span><h2>把问题留在具体步骤里</h2></div><p><ShieldCheck :size="16" />仅统计审核通过的评论与回复</p></div>
          <div class="comments-layout">
            <form class="comment-form" @submit.prevent="submitComment">
              <div class="comment-form-top">
                <div class="comment-avatar-preview"><UserRound :size="22" /></div>
                <div><strong>{{ commentForm.nickname.trim() || '匿名用户' }}</strong><span>{{ qqHint ? '评论通过后会使用 QQ 头像' : '无需登录，留下你的使用体验或问题' }}</span></div>
              </div>
              <div v-if="replyTo" class="replying-note">正在回复 <strong>@{{ replyTo.name }}</strong><button type="button" @click="cancelReply">取消</button></div>
              <textarea ref="commentInput" v-model="commentContent" rows="5" maxlength="500" placeholder="建议写明你操作到哪一步、看到了什么提示……" aria-label="评论内容"></textarea>
              <div class="comment-fields">
                <label><span>昵称 <small>可选</small></span><input v-model="commentForm.nickname" maxlength="16" autocomplete="nickname" placeholder="留空则匿名" /></label>
                <label><span>QQ 号 <small>可选 · 不公开展示</small></span><input v-model="commentForm.qq" maxlength="11" inputmode="numeric" autocomplete="off" placeholder="仅用于生成头像" /></label>
              </div>
              <label class="hp-field" aria-hidden="true"><span>网站</span><input v-model="commentForm.website" tabindex="-1" autocomplete="off" /></label>
              <div class="comment-form-bottom"><span>{{ commentContent.length }} / 500</span><button class="button button-primary" type="submit" :disabled="submitting"><LoaderCircle v-if="submitting" class="spin" :size="16" /><Send v-else :size="16" />{{ submitting ? '提交中' : '提交审核' }}</button></div>
              <div v-if="submitted" class="submitted-note"><CheckCircle2 :size="18" />已收到你的评论。审核通过后会显示在下方。</div>
            </form>
            <div class="comment-list">
              <div v-if="commentsLoading" class="comments-loading"><LoaderCircle class="spin" :size="20" />正在加载评论</div>
              <div v-else-if="commentsError" class="comments-empty"><MessageCircle :size="28" /><p>{{ commentsError }}</p></div>
              <div v-else-if="!topLevelComments.length" class="comments-empty"><MessageCircle :size="28" /><p>还没有公开评论，欢迎留下第一条经过验证的经验。</p></div>
              <template v-else>
                <article v-for="comment in topLevelComments" :key="comment.id" class="comment-thread">
                  <div class="comment-item">
                    <div class="default-avatar"><img v-if="comment.avatar_url" :src="comment.avatar_url" :alt="`${comment.name}的头像`" loading="lazy" /><span v-else>{{ initials(comment.name) }}</span></div>
                    <div><div class="comment-author"><strong>{{ comment.name }}</strong><span v-if="comment.is_admin" class="admin-badge">管理员</span><span>{{ formatDateTime(comment.created_at) }}</span></div><p>{{ comment.content }}</p><button type="button" @click="startReply(comment)">回复</button></div>
                  </div>
                  <div v-if="repliesFor(comment.id).length" class="comment-replies">
                    <div v-for="reply in repliesFor(comment.id)" :key="reply.id" class="comment-item">
                      <div class="default-avatar"><img v-if="reply.avatar_url" :src="reply.avatar_url" :alt="`${reply.name}的头像`" loading="lazy" /><span v-else>{{ initials(reply.name) }}</span></div>
                      <div><div class="comment-author"><strong>{{ reply.name }}</strong><span v-if="reply.is_admin" class="admin-badge">管理员</span><span>{{ formatDateTime(reply.created_at) }}</span></div><p>{{ reply.content }}</p></div>
                    </div>
                  </div>
                </article>
                <div v-if="commentPageCount > 1" class="comments-pagination">
                  <button type="button" aria-label="上一页" :disabled="commentPage <= 1" @click="gotoCommentPage(commentPage - 1)"><ChevronLeft :size="15" /></button>
                  <template v-for="(p, i) in commentPages" :key="`${p}-${i}`">
                    <span v-if="p === '…'" class="page-ellipsis">…</span>
                    <button v-else type="button" :class="{ active: p === commentPage }" @click="gotoCommentPage(p)">{{ p }}</button>
                  </template>
                  <button type="button" aria-label="下一页" :disabled="commentPage >= commentPageCount" @click="gotoCommentPage(commentPage + 1)"><ChevronRight :size="15" /></button>
                  <span class="page-info">共 {{ commentTotal }} 条</span>
                </div>
              </template>
            </div>
          </div>
        </section>

        <section v-if="related.length" class="related-tutorials page-shell">
          <div class="section-heading compact-heading"><div><span class="section-number">继续阅读</span><h2>下一篇，接着解决问题</h2></div><RouterLink to="/" class="text-link">全部教程<ArrowRight :size="17" /></RouterLink></div>
          <div class="tutorial-grid"><TutorialCard v-for="item in related" :key="item.id" :tutorial="item" /></div>
        </section>
      </template>
    </main>
    <SiteFooter />

    <Teleport to="body">
      <div v-if="lightboxSrc" class="lightbox" role="dialog" aria-modal="true" aria-label="教程图片预览" @click.self="closeLightbox"><button ref="lightboxClose" type="button" aria-label="关闭图片预览" @click="closeLightbox"><X :size="24" /></button><img :src="lightboxSrc" :alt="lightboxAlt" /></div>
      <Transition name="toast"><div v-if="toast" class="toast-message" role="status" aria-live="polite"><CheckCircle2 :size="18" />{{ toast }}</div></Transition>
    </Teleport>
  </div>
</template>
