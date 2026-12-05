<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRouter } from 'vue-router'
import DOMPurify from 'dompurify'
import {
  ArrowLeft, Bell, Bold, Check, CheckCircle2, ChevronDown, Clock3, Code2, Download,
  Eye, FileArchive, FileText, FolderOpen, Heart, ImageIcon, Italic, LayoutDashboard,
  Link2, List, LoaderCircle, LogOut, Menu, MessageCircle, Paperclip,
  Pencil, Plus, Search, ShieldCheck, Tag, Trash2, Underline, Upload, X,
} from 'lucide-vue-next'
import BrandLogo from '../components/BrandLogo.vue'
import InkText from '../components/InkText.vue'
import { adminApi, ApiError } from '../lib/client'
import type { AdminSession, AdminStats, Attachment, Category, CommentItem, Tag as ContentTag, TutorialDetail, TutorialPayload, TutorialSummary } from '../lib/api'
import { formatBytes, formatDate, formatDateTime, formatCount, initials } from '../lib/format'
import { setSEO } from '../lib/seo'

type AdminView = 'dashboard' | 'articles' | 'editor' | 'taxonomy' | 'comments' | 'attachments' | 'settings'
type ArticleStatus = '' | 'draft' | 'published'
type CommentTab = 'pending' | 'published' | 'rejected'

const router = useRouter()
const activeView = ref<AdminView>('dashboard')
const sidebarOpen = ref(false)
const session = ref<AdminSession | null>(null)
const toast = ref('')
let toastTimer: ReturnType<typeof setTimeout> | undefined
const notify = (message: string) => {
  toast.value = message
  if (toastTimer) clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toast.value = '' }, 3000)
}

const handleError = (error: unknown, fallback: string) => {
  if (error instanceof ApiError && error.status === 401) {
    void router.replace({ name: 'admin-login' })
    return
  }
  notify(error instanceof ApiError ? error.message : fallback)
}

const navItems = [
  { id: 'dashboard' as const, label: '数据概览', icon: LayoutDashboard },
  { id: 'articles' as const, label: '教程管理', icon: FileText },
  { id: 'editor' as const, label: '新建教程', icon: Pencil },
  { id: 'taxonomy' as const, label: '分类与标签', icon: Tag },
  { id: 'comments' as const, label: '评论审核', icon: MessageCircle },
  { id: 'attachments' as const, label: '附件管理', icon: Paperclip },
  { id: 'settings' as const, label: '账号安全', icon: ShieldCheck },
]
const viewTitles: Record<AdminView, [string, string]> = {
  dashboard: ['继续把经验写清楚。', '这里是最新的内容与互动概况。'],
  articles: ['教程管理', '检索、编辑并管理所有教程的发布状态。'],
  editor: ['编辑教程', '用清晰的步骤组织内容，保存后可随时继续。'],
  taxonomy: ['分类与标签', '维护稳定的内容结构，让读者更容易找到教程。'],
  comments: ['评论审核', '只有通过审核的评论才会公开展示。'],
  attachments: ['附件管理', '统一维护教程中使用的压缩包与说明文件。'],
  settings: ['账号安全', '修改管理员登录账号与密码，改动立即生效。'],
}

const stats = ref<AdminStats | null>(null)
const statsLoading = ref(true)
const categories = ref<Category[]>([])
const tags = ref<ContentTag[]>([])
const taxonomyLoading = ref(false)

const loadSession = async () => {
  try {
    session.value = await adminApi.session()
  } catch (error) {
    handleError(error, '登录状态检查失败')
  }
}
const loadStats = async () => {
  statsLoading.value = true
  try {
    stats.value = await adminApi.stats()
  } catch (error) {
    handleError(error, '统计数据加载失败')
  } finally {
    statsLoading.value = false
  }
}
const loadTaxonomy = async () => {
  taxonomyLoading.value = true
  try {
    const [categoryData, tagData] = await Promise.all([adminApi.categories(), adminApi.tags()])
    categories.value = categoryData
    tags.value = tagData
  } catch (error) {
    handleError(error, '分类与标签加载失败')
  } finally {
    taxonomyLoading.value = false
  }
}

const articles = ref<TutorialSummary[]>([])
const articleTotal = ref(0)
const articlePage = ref(1)
const articlesLoading = ref(false)
const articlesError = ref('')
const articleQuery = ref('')
const articleStatus = ref<ArticleStatus>('')
const articleCategory = ref('')
let articleTimer: ReturnType<typeof setTimeout> | undefined
const loadArticles = async () => {
  articlesLoading.value = true
  articlesError.value = ''
  try {
    const data = await adminApi.tutorials({
      q: articleQuery.value.trim() || undefined,
      status: articleStatus.value || undefined,
      category: articleCategory.value || undefined,
      page: articlePage.value,
      page_size: 20,
    })
    articles.value = data.items
    articleTotal.value = data.total
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) handleError(error, '')
    else articlesError.value = error instanceof ApiError ? error.message : '教程列表加载失败'
  } finally {
    articlesLoading.value = false
  }
}
watch([articleQuery, articleStatus, articleCategory], () => {
  if (activeView.value !== 'articles') return
  articlePage.value = 1
  if (articleTimer) clearTimeout(articleTimer)
  articleTimer = setTimeout(() => void loadArticles(), 300)
})

const editor = ref<HTMLDivElement>()
const editorLoading = ref(false)
const saving = ref(false)
const savingStatus = ref<0 | 1>(0)
const editingID = ref<number | null>(null)
const editorTextLength = ref(0)
const editorAttachments = ref<Attachment[]>([])
const coverInput = ref<HTMLInputElement>()
const editorImageInput = ref<HTMLInputElement>()
const editorAttachmentInput = ref<HTMLInputElement>()
const uploadingCover = ref(false)
const uploadingEditorImage = ref(false)
const uploadingEditorAttachment = ref(false)
const editorDirty = ref(false)
let suppressEditorDirty = false
const editorForm = reactive({
  title: '', summary: '', category_id: 0, tag_ids: [] as number[], cover_url: '', status: 0, featured: false, toc_depth: 3,
})

// 工具栏吸顶后在视口最上方，上方没有空间显示提示浮层，换成向下弹出。
// 用「工具栏是否贴到视口顶」判断，比 IntersectionObserver 简单且没有闪烁。
const toolbar = ref<HTMLDivElement>()
const toolbarStuck = ref(false)
const updateToolbarStuck = () => {
  if (!toolbar.value) return
  const top = toolbar.value.getBoundingClientRect().top
  toolbarStuck.value = top <= 1
}
const emptyEditorHTML = '<h2>开始前准备</h2><p>在这里写清读者开始操作前需要准备的软件、账号或文件。</p><h2>具体步骤</h2><p>把操作拆成清楚的步骤，并告诉读者如何确认每一步已经完成。</p>'
// 记住编辑器内最后一次选区：点下拉框/按钮会抢走焦点，exec 前用它把光标放回原处
let savedRange: Range | null = null
// 编辑器右侧「本篇目录」：只按正文里标题的先后顺序列出，层级完全由作者指定。
// level 取值 1=父级，2=子级，0=不进目录。默认按标签猜一次（h2→父级、h3→子级、
// h4→不进），作者只需改不合适的项。
type OutlineItem = { level: 0 | 1 | 2; text: string; auto: 0 | 1 | 2 }
const outline = ref<OutlineItem[]>([])
const outlineLevelFor = (tag: number): 0 | 1 | 2 => (tag === 2 ? 1 : tag === 3 ? 2 : 0)
// 载入新文档期间不继承旧目录项（否则跨文章串数据）；日常编辑输入时继承，
// 这样在正文里增删文字不会重置作者已经设好的层级。
let outlineResetPending = false
const refreshOutline = () => {
  const canvas = editor.value
  if (!canvas) return
  if (outlineResetPending) {
    outline.value = []
    outlineResetPending = false
  }
  const previous = outline.value
  const headings = [...canvas.querySelectorAll<HTMLElement>('h2, h3, h4')]
  outline.value = headings.map((heading, index) => {
    const text = (heading.textContent ?? '').trim()
    const tagged = outlineLevelFor(Number(heading.tagName[1]))
    // 作者已经手动设置过的项保持不变（按序号对应）；新标题用标签默认值。
    const kept = previous[index]
    const level: 0 | 1 | 2 = kept ? kept.level : tagged
    return { level, text, auto: tagged }
  })
}
const setOutlineLevel = (index: number, level: 0 | 1 | 2) => {
  if (!outline.value[index]) return
  outline.value[index] = { ...outline.value[index], level }
  if (!suppressEditorDirty) editorDirty.value = true
}
// 保存时把作者的选择转成 API 需要的 toc_items（不含「不进目录」项）。
// 显式记录每一行的层级（包括 0=不进目录），这样才能区分「作者要求不进」
// 与「还没设置过、需要按标题兜底推断」。
const tocItemsPayload = () => outline.value.map((item, index) => ({ index, level: item.level }))
const syncEditorState = () => {
  if (!editor.value) return
  editorTextLength.value = (editor.value.textContent ?? '').replace(/\s/g, '').length
  refreshOutline()
  if (!suppressEditorDirty) editorDirty.value = true
}
const setEditorContent = async (html: string) => {
  activeView.value = 'editor'
  // 画布仅在非加载态渲染；先关掉加载态，否则 editor ref 为 null，内容会被静默丢弃
  editorLoading.value = false
  suppressEditorDirty = true
  // 载入新文档前标记「不继承旧目录」，refreshOutline 会在下一次重构时清空，
  // 否则会按序号继承上一篇文章的层级，新建/切换教程时静默套用上一篇的设置。
  outlineResetPending = true
  await nextTick()
  if (editor.value) {
    editor.value.innerHTML = DOMPurify.sanitize(html, { USE_PROFILES: { html: true }, FORBID_TAGS: ['style', 'form', 'input', 'textarea', 'button', 'iframe'], FORBID_ATTR: ['style'] })
    syncEditorState()
    refreshOutline()
  }
  await nextTick()
  suppressEditorDirty = false
  editorDirty.value = false
}
const resetEditor = async () => {
  editingID.value = null
  editorAttachments.value = []
  pendingTocItems = []
  Object.assign(editorForm, {
    title: '', summary: '', category_id: categories.value[0]?.id ?? 0,
    tag_ids: [], cover_url: '', status: 0, featured: false, toc_depth: 3,
  })
  await setEditorContent(emptyEditorHTML)
}
// 连续点两篇教程时，先到的响应会把后一篇的目录设置套到前一篇上。
// 用请求序号丢弃过期响应，并让「打开中」的按钮不可重复触发。
let editSeq = 0
const editTutorial = async (id: number) => {
  if (editorLoading.value) return
  const seq = ++editSeq
  editorLoading.value = true
  try {
    const detail = await adminApi.tutorial(id)
    if (seq !== editSeq) return
    editingID.value = detail.id
    pendingTocItems = detail.toc_items ?? []
    Object.assign(editorForm, {
      title: detail.title,
      summary: detail.summary,
      category_id: detail.category.id,
      tag_ids: detail.tags.map((tag) => tag.id),
      cover_url: detail.cover_url,
      status: detail.status ?? 0,
      featured: detail.featured,
      toc_depth: detail.toc_depth ?? 3,
    })
    editorAttachments.value = detail.attachments ?? []
    await setEditorContent(detail.content_html)
    applyPendingTocItems()
  } catch (error) {
    if (seq !== editSeq) return
    // 加载失败时清掉待应用的目录设置，避免残留到下一个人打开的教程
    pendingTocItems = []
    handleError(error, '教程内容加载失败')
  } finally {
    if (seq === editSeq) editorLoading.value = false
  }
}
// 服务器保存的 toc_items 要等正文渲染、目录生成之后再覆盖到面板上。
let pendingTocItems: { index: number; level: number }[] = []
const applyPendingTocItems = () => {
  if (!pendingTocItems.length) return
  const byIndex = new Map(pendingTocItems.map((item) => [item.index, item.level]))
  outline.value = outline.value.map((item, index) => {
    const saved = byIndex.get(index)
    // 0 也必须是有效值：作者明确设过「不进目录」，重新打开编辑器时要如实还原，
    // 否则会退回按 h2/h3 自动推断的默认层级，设置看起来“没保存”。
    return saved === 0 || saved === 1 || saved === 2 ? { ...item, level: saved } : item
  })
  pendingTocItems = []
}
const toggleEditorTag = (id: number) => {
  editorForm.tag_ids = editorForm.tag_ids.includes(id)
    ? editorForm.tag_ids.filter((item) => item !== id)
    : [...editorForm.tag_ids, id]
}
watch(editorForm, () => {
  if (activeView.value === 'editor' && !suppressEditorDirty) editorDirty.value = true
}, { deep: true })
// 工具栏按钮的激活态：加粗/斜体/下划线/列表是「开关」，开启时常亮、关闭时熄灭。
// 判定分两层：先看光标所在节点的祖先标签（对 <strong>/<em>/<u> 可靠），
// 折叠光标刚点按钮时 DOM 还没有标记，再用浏览器的待生效状态兜底，
// 这样点下去按钮立刻常亮，而不是等敲第一个字才亮。
const formatState = reactive({ bold: false, italic: false, underline: false, list: false })
const refreshFormatState = () => {
  const canvas = editor.value
  const selection = window.getSelection()
  const anchor = selection?.anchorNode
  // 光标离开编辑器时全部熄灭：否则会保留上一次的常亮状态，看起来像关不掉。
  if (!canvas || !anchor || !canvas.contains(anchor)) {
    Object.assign(formatState, { bold: false, italic: false, underline: false, list: false })
    return
  }
  if (selection.rangeCount > 0) savedRange = selection.getRangeAt(0).cloneRange()
  let bold = false
  let italic = false
  let underline = false
  let list = false
  let node: Node | null = anchor
  while (node && node !== canvas) {
    if (node.nodeType === 1) {
      const el = node as Element
      const tag = el.tagName
      const cls = el.getAttribute('class') ?? ''
      if (tag === 'STRONG' || tag === 'B' || /font-(bold|semibold)/.test(cls)) bold = true
      if (tag === 'EM' || tag === 'I') italic = true
      if (tag === 'U') underline = true
      if (tag === 'UL' || tag === 'OL' || tag === 'LI') list = true
    }
    node = node.parentNode
  }
  if (selection.isCollapsed) {
    try {
      bold = bold || document.queryCommandState('bold')
      italic = italic || document.queryCommandState('italic')
      underline = underline || document.queryCommandState('underline')
      list = list || document.queryCommandState('insertUnorderedList')
    } catch {
      // 个别浏览器对未支持的命令会抛错，忽略即可
    }
  }
  Object.assign(formatState, { bold, italic, underline, list })
}
// 点右侧目录项：把光标送到对应标题，便于就地修改
const jumpToOutline = (index: number) => {
  const canvas = editor.value
  if (!canvas) return
  const heading = [...canvas.querySelectorAll<HTMLElement>('h2, h3, h4')][index]
  if (!heading) return
  heading.scrollIntoView({ block: 'center', behavior: 'smooth' })
  canvas.focus()
  const range = document.createRange()
  range.selectNodeContents(heading)
  range.collapse(false)
  const selection = window.getSelection()
  selection?.removeAllRanges()
  selection?.addRange(range)
  savedRange = range.cloneRange()
  refreshFormatState()
}
const exec = (command: string, value?: string) => {
  const canvas = editor.value
  if (!canvas) return
  // 选区若不在编辑器内（例如刚点过别处），把光标放到正文末尾再执行；
  // 选区仍在编辑器内时不能用 focus()——它会重置光标位置，导致格式应用到错误的地方
  const selection = window.getSelection()
  const inside = !!(selection && selection.rangeCount > 0 && selection.anchorNode && canvas.contains(selection.anchorNode))
  if (!inside) {
    canvas.focus()
    if (savedRange && canvas.contains(savedRange.startContainer)) {
      selection?.removeAllRanges()
      selection?.addRange(savedRange)
    } else {
      const range = document.createRange()
      range.selectNodeContents(canvas)
      range.collapse(false)
      selection?.removeAllRanges()
      selection?.addRange(range)
    }
  }
  document.execCommand(command, false, value)
  syncEditorState()
  // 用户刚点了开关，状态以他的意图为准：点击后的状态 = 点击前的反。
  // 不能只靠 refreshFormatState 重新推断——关闭加粗时 DOM 里的 <strong> 往往
  // 要等下一次输入才真正削弱，queryCommandState 也可能滞后，按钮就会「关不掉」，
  // 必须等再敲一个字才变回无色。（选中文字的情况交给 refreshFormatState 重新判定）
  const toggles: Record<string, keyof typeof formatState> = {
    bold: 'bold',
    italic: 'italic',
    underline: 'underline',
    insertUnorderedList: 'list',
  }
  const key = toggles[command]
  if (key && window.getSelection()?.isCollapsed) {
    formatState[key] = !formatState[key]
    return
  }
  refreshFormatState()
}
const wrapSelectionClass = (className: string) => {
  const selection = window.getSelection()
  if (!selection || selection.rangeCount === 0 || selection.isCollapsed || !editor.value?.contains(selection.anchorNode)) {
    notify('先选中需要设置粗细的文字')
    return
  }
  const range = selection.getRangeAt(0)
  const span = document.createElement('span')
  span.className = className
  span.appendChild(range.extractContents())
  range.insertNode(span)
  selection.removeAllRanges()
  const newRange = document.createRange()
  newRange.selectNodeContents(span)
  selection.addRange(newRange)
  syncEditorState()
}
// 三个可直接选的色块：绿（提示）、橙（警告）、深墨（重点）。
// 都走站内既有配色，保证与页面风格一致且有明显对比。
type CalloutTone = 'note' | 'warn' | 'key'
const calloutTones: { key: CalloutTone; tip: string; heading: string }[] = [
  { key: 'note', tip: '绿色提示块', heading: '提示' },
  { key: 'warn', tip: '橙色警告块', heading: '注意' },
  { key: 'key', tip: '深色重点块', heading: '重点' },
]
// 色块是 <div>，浏览器在 div 内按回车只会继续造内部段落，光标没有「跳出」的原生行为，
// 用户写完内容永远走不出色块。这里显式处理：当光标在色块最后一个可编辑块的末尾时，
// 回车改为在色块之后新建一个段落并把光标放进去。
const calloutSelector = '.article-note, .callout-warn, .verification-box'
const onEditorKeydown = (event: KeyboardEvent) => {
  if (event.key !== 'Enter' || event.shiftKey || event.isComposing) return
  const canvas = editor.value
  if (!canvas) return
  const selection = window.getSelection()
  if (!selection || selection.rangeCount === 0 || !selection.isCollapsed) return
  const anchor = selection.anchorNode
  if (!anchor || !canvas.contains(anchor)) return
  const element = anchor.nodeType === 1 ? (anchor as HTMLElement) : anchor.parentElement
  const callout = element?.closest<HTMLElement>(calloutSelector)
  if (!callout || !canvas.contains(callout)) return

  // 浏览器在色块这种嵌套结构里按回车不会换行（实测 beforeinput/input 都不触发），
  // 所以回车必须由这里处理，规则只有两条：
  //  1. 光标在色块最后一行 → 跳到色块外新建段落；
  //  2. 在其他行 → 在光标处切分新段落（相当于块内分段），留在块内。
  // 不再有「交还给浏览器」的分支，否则会出现按多少次回车都没反应的情况。
  event.preventDefault()

  const block = callout.lastElementChild as HTMLElement | null
  const inLast = !!block?.contains(anchor)

  if (inLast) {
    // 要在块外新建一段；若块内最后一行本来就是空的，则直接复用它作为「块外段落」
    // ——复用的前提是它没有文字也没有图片，否则会把用户写好的内容搬出色块。
    const isEmpty = (block?.textContent ?? '').trim() === '' && !block?.querySelector('img')
    let paragraph: HTMLElement
    if (isEmpty && block && block !== callout.firstElementChild) {
      // 空行移出色块：这是用户连按回车的常见意图；补一个 br 保证有行高
      if (block.childNodes.length === 0) block.appendChild(document.createElement('br'))
      callout.after(block)
      paragraph = block
    } else if (isEmpty && block && block === callout.firstElementChild) {
      // 色块只剩空行：直接在其后就地新建
      paragraph = document.createElement('p')
      paragraph.appendChild(document.createElement('br'))
      callout.after(paragraph)
    } else {
      paragraph = document.createElement('p')
      paragraph.appendChild(document.createElement('br'))
      callout.after(paragraph)
    }
    const caret = document.createRange()
    caret.setStart(paragraph, 0)
    caret.collapse(true)
    selection.removeAllRanges()
    selection.addRange(caret)
    syncEditorState()
    return
  }

  // 光标不在最后一行：在当前位置切分，新段落留在色块内。
  // 关键：只把「光标到当前段落末尾」的文字搬到新段落，绝不能用
  // setEndAfter(callout) —— 那会把色块本身及后面的兄弟节点一起切走，
  // 产生 <p><div class="article-note">…</div></p> 这种非法嵌套。
  const range = selection.getRangeAt(0)
  // 找到光标所在、且是色块直接子元素的段落
  const currentBlock = element?.parentElement === callout
    ? element
    : element?.closest<HTMLElement>('.article-note > p, .callout-warn > p, .verification-box > p')
  const movable = document.createRange()
  movable.setStart(range.endContainer, range.endOffset)
  if (currentBlock) {
    movable.setEnd(currentBlock, currentBlock.childNodes.length)
  } else {
    // 找不到可切分的段落时退化为「在块尾新建空段落」
    movable.setStart(callout, callout.childNodes.length)
    movable.setEnd(callout, callout.childNodes.length)
  }
  const tail = movable.extractContents()
  const newParagraph = document.createElement('p')
  if ((tail.textContent ?? '').trim() === '' && !(tail instanceof DocumentFragment && tail.querySelector?.('img'))) {
    newParagraph.appendChild(document.createElement('br'))
  } else {
    newParagraph.appendChild(tail)
  }
  if (currentBlock && currentBlock.parentElement === callout) {
    currentBlock.after(newParagraph)
  } else {
    callout.appendChild(newParagraph)
  }
  const caret = document.createRange()
  caret.setStart(newParagraph, 0)
  caret.collapse(true)
  selection.removeAllRanges()
  selection.addRange(caret)
  syncEditorState()
}
const insertCallout = (tone: CalloutTone) => {
  const canvas = editor.value
  if (!canvas) return
  const className = tone === 'note' ? 'article-note' : tone === 'warn' ? 'callout-warn' : 'verification-box'
  const heading = calloutTones.find((item) => item.key === tone)?.heading ?? '提示'
  // 用真实 DOM 节点插入，而不是 execCommand('insertHTML')：
  // 后者会按浏览器的 HTML 解析规则重排内容，容易把相邻的 <strong>/<p> 拆掉。
  const block = document.createElement('div')
  block.className = className
  const strong = document.createElement('strong')
  strong.textContent = heading
  const para = document.createElement('p')
  para.textContent = '在这里填写内容'
  block.append(strong, para)
  canvas.focus()
  const selection = window.getSelection()
  const inside = !!(selection && selection.rangeCount > 0 && selection.anchorNode && canvas.contains(selection.anchorNode))

  // 色块是块级结构，不能塞进 <p> 里，也绝不能删掉用户选中的文字。
  // 因此先把光标所在的最外层段落定位好，再在它后面插入色块。
  if (inside) {
    const anchor = selection!.anchorNode as Node
    const startEl = (anchor.nodeType === 1 ? anchor : anchor.parentElement) as HTMLElement | null
    // 找到 canvas 的直接子元素（最外层段落/标题），色块插在它后面
    let top: HTMLElement | null = startEl
    while (top && top.parentElement && top.parentElement !== canvas) top = top.parentElement
    if (top && top.parentElement === canvas && top !== block) {
      top.after(block)
    } else {
      canvas.appendChild(block)
    }
  } else {
    canvas.appendChild(block)
  }
  // 选中占位文字而不是把光标放在它前面：用户直接打字就会替换掉「在这里填写内容」，
  // 不用手动删。若想保留占位文字，点一下正文即可取消选中。
  const pick = document.createRange()
  pick.selectNodeContents(para)
  selection!.removeAllRanges()
  selection!.addRange(pick)
  syncEditorState()
}
const insertCodeBlock = () => {
  const selection = window.getSelection()
  let text = selection && !selection.isCollapsed ? selection.toString() : '在这里输入代码'
  const pre = document.createElement('pre')
  const code = document.createElement('code')
  code.textContent = text
  pre.appendChild(code)
  editor.value?.focus()
  document.execCommand('insertHTML', false, pre.outerHTML)
  syncEditorState()
}
const insertLink = () => {
  const raw = window.prompt('输入链接地址（http:// 或 https://）')
  if (!raw) return
  try {
    const parsed = new URL(raw)
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') throw new Error()
    exec('createLink', parsed.toString())
  } catch {
    notify('链接格式不正确')
  }
}
const chooseCover = () => coverInput.value?.click()
const uploadCover = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  uploadingCover.value = true
  try {
    const uploaded = await adminApi.uploadImage(file)
    editorForm.cover_url = uploaded.variants['960'] ?? uploaded.url
    notify('封面已上传并生成多尺寸版本')
  } catch (error) {
    handleError(error, '封面图片上传失败')
  } finally {
    uploadingCover.value = false
  }
}
const chooseEditorImage = () => {
  const selection = window.getSelection()
  savedRange = selection && selection.rangeCount > 0 ? selection.getRangeAt(0).cloneRange() : null
  editorImageInput.value?.click()
}
const insertUploadedImage = (url: string, alt: string) => {
  if (!editor.value) return
  editor.value.focus()
  const image = document.createElement('img')
  image.src = url
  image.alt = alt
  image.loading = 'lazy'
  image.decoding = 'async'
  if (savedRange && editor.value.contains(savedRange.commonAncestorContainer)) {
    savedRange.deleteContents()
    savedRange.insertNode(image)
    const selection = window.getSelection()
    const nextRange = document.createRange()
    nextRange.setStartAfter(image)
    nextRange.collapse(true)
    selection?.removeAllRanges()
    selection?.addRange(nextRange)
  } else {
    editor.value.appendChild(image)
  }
  syncEditorState()
}
const uploadEditorImage = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  uploadingEditorImage.value = true
  try {
    const uploaded = await adminApi.uploadImage(file)
    insertUploadedImage(uploaded.variants['960'] ?? uploaded.url, file.name.replace(/\.[^.]+$/, ''))
    notify('图片已插入正文')
  } catch (error) {
    handleError(error, '图片上传失败')
  } finally {
    uploadingEditorImage.value = false
  }
}
const saveTutorial = async (status: 0 | 1) => {
  if (saving.value) return
  if (!editorForm.title.trim()) {
    notify('请填写教程标题')
    return
  }
  if (!editorForm.category_id) {
    notify('请选择内容分类')
    return
  }
  const contentHTML = editor.value?.innerHTML ?? ''
  if (status === 1 && (editor.value?.textContent ?? '').trim().length < 20) {
    notify('发布前正文至少需要 20 个可见字符')
    return
  }
  saving.value = true
  savingStatus.value = status
  const payload: TutorialPayload = {
    title: editorForm.title.trim(),
    summary: editorForm.summary.trim(),
    content_html: contentHTML,
    category_id: editorForm.category_id,
    tag_ids: editorForm.tag_ids,
    cover_url: editorForm.cover_url,
    // 「保存草稿」不应让已发布教程下线：已发布时仍按已发布保存，只保存内容改动。
    // 真正要下线，用发布设置里的状态按钮明确操作，不靠「保存草稿」误触。
    status: status === 0 && editorForm.status === 1 ? 1 : status,
    // 精选标记按用户勾选原样提交，不因「保存草稿」清零：
    // 草稿不会出现在首页（后台查询限定 status=1），重新发布后精选自动恢复。
    featured: editorForm.featured,
    toc_depth: editorForm.toc_depth,
    toc_items: tocItemsPayload(),
  }
  try {
    // 记录请求发出时的内容，响应回来后若正文已被改动，就不清脏标记，
    // 避免「保存期间继续输入的内容」被误当成已保存。
    const contentAtRequest = contentHTML
    const saved = editingID.value
      ? await adminApi.updateTutorial(editingID.value, payload)
      : await adminApi.createTutorial(payload)
    editingID.value = saved.id
    const changedDuringSave = (editor.value?.innerHTML ?? '') !== contentAtRequest
    suppressEditorDirty = true
    // 以服务器返回的状态为准（已发布教程点「保存草稿」时实际仍是已发布）
    editorForm.status = saved.status ?? status
    // 后端现在对草稿也会返回附件列表，保存响应就是权威结果，直接采用。
    editorAttachments.value = saved.attachments ?? []
    await nextTick()
    suppressEditorDirty = false
    editorDirty.value = changedDuringSave
    const keepPublished = status === 0 && (saved.status ?? 0) === 1
    notify(status === 1 ? (keepPublished ? '教程已更新' : '教程已发布') : keepPublished ? '已保存（教程仍保持发布状态）' : '草稿已保存')
    void loadStats()
    void loadArticles()
  } catch (error) {
    handleError(error, '教程保存失败')
  } finally {
    saving.value = false
  }
}
// 「转为草稿」是明确的下线操作：saveTutorial 会保持已发布状态不动，
// 所以下线必须走这条独立路径，直接提交 status=0。
const unpublishing = ref(false)
const unpublishTutorial = async () => {
  if (saving.value || !editingID.value) return
  if (!window.confirm('转为草稿后，读者将无法访问这篇教程。确定继续？')) return
  unpublishing.value = true
  saving.value = true
  savingStatus.value = 0
  try {
    const payload: TutorialPayload = {
      title: editorForm.title.trim(),
      summary: editorForm.summary.trim(),
      content_html: editor.value?.innerHTML ?? '',
      category_id: editorForm.category_id,
      tag_ids: editorForm.tag_ids,
      cover_url: editorForm.cover_url,
      status: 0,
      featured: editorForm.featured,
      toc_depth: editorForm.toc_depth,
      toc_items: tocItemsPayload(),
    }
    const saved = await adminApi.updateTutorial(editingID.value, payload)
    suppressEditorDirty = true
    editorForm.status = 0
    editorAttachments.value = saved.attachments ?? []
    await nextTick()
    suppressEditorDirty = false
    editorDirty.value = false
    notify('已转为草稿，读者端不再显示')
    void loadStats()
    void loadArticles()
  } catch (error) {
    handleError(error, '转为草稿失败')
  } finally {
    saving.value = false
    unpublishing.value = false
  }
}
const deleteTutorial = async (item: TutorialSummary) => {
  if (!window.confirm(`确定删除《${item.title}》？评论、附件和统计数据也会一并删除。`)) return
  try {
    await adminApi.deleteTutorial(item.id)
    if (editingID.value === item.id) await resetEditor()
    notify('教程已删除')
    await Promise.all([loadArticles(), loadStats()])
  } catch (error) {
    handleError(error, '教程删除失败')
  }
}
const loadEditorAttachments = async () => {
  if (!editingID.value) return
  try {
    const all = await adminApi.attachments()
    editorAttachments.value = all.filter((item) => item.tutorial_id === editingID.value)
  } catch (error) {
    handleError(error, '附件加载失败')
  }
}
const uploadEditorAttachment = async (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !editingID.value) {
    if (!editingID.value) notify('请先保存教程，再上传附件')
    return
  }
  uploadingEditorAttachment.value = true
  try {
    await adminApi.uploadAttachment(editingID.value, file)
    await loadEditorAttachments()
    notify('附件已上传')
  } catch (error) {
    handleError(error, '附件上传失败')
  } finally {
    uploadingEditorAttachment.value = false
  }
}
const deleteEditorAttachment = async (attachment: Attachment) => {
  if (!window.confirm(`删除附件“${attachment.name}”？`)) return
  try {
    await adminApi.deleteAttachment(attachment.id)
    editorAttachments.value = editorAttachments.value.filter((item) => item.id !== attachment.id)
    notify('附件已删除')
  } catch (error) {
    handleError(error, '附件删除失败')
  }
}

const categoryDraft = reactive({ id: 0, name: '', description: '', sort_order: 0 })
const categorySaving = ref(false)
const resetCategoryDraft = () => Object.assign(categoryDraft, { id: 0, name: '', description: '', sort_order: categories.value.length * 10 + 10 })
const editCategory = (category: Category) => Object.assign(categoryDraft, { id: category.id, name: category.name, description: category.description, sort_order: category.sort_order })
const saveCategory = async () => {
  if (!categoryDraft.name.trim()) {
    notify('请填写分类名称')
    return
  }
  categorySaving.value = true
  const wasEdit = categoryDraft.id > 0
  try {
    const payload = { name: categoryDraft.name.trim(), description: categoryDraft.description.trim(), sort_order: Number(categoryDraft.sort_order) || 0 }
    if (categoryDraft.id) await adminApi.updateCategory(categoryDraft.id, payload)
    else await adminApi.createCategory(payload)
    await loadTaxonomy()
    resetCategoryDraft()
    notify(wasEdit ? '分类已更新' : '分类已创建')
  } catch (error) {
    handleError(error, '分类保存失败')
  } finally {
    categorySaving.value = false
  }
}
const deleteCategory = async (category: Category) => {
  if (!window.confirm(`确定删除分类“${category.name}”？分类下有教程时不会被删除。`)) return
  try {
    await adminApi.deleteCategory(category.id)
    await loadTaxonomy()
    notify('分类已删除')
  } catch (error) {
    handleError(error, '分类删除失败')
  }
}
const newTagName = ref('')
const addTag = async () => {
  if (!newTagName.value.trim()) return
  try {
    await adminApi.createTag(newTagName.value.trim())
    newTagName.value = ''
    await loadTaxonomy()
    notify('标签已添加')
  } catch (error) {
    handleError(error, '标签添加失败')
  }
}
const renameTag = async (tag: ContentTag) => {
  const value = window.prompt('修改标签名称', tag.name)
  if (!value || value.trim() === tag.name) return
  try {
    await adminApi.updateTag(tag.id, value.trim())
    await loadTaxonomy()
    notify('标签已更新')
  } catch (error) {
    handleError(error, '标签更新失败')
  }
}
const deleteTag = async (tag: ContentTag) => {
  if (!window.confirm(`删除标签“${tag.name}”？教程内容不会被删除。`)) return
  try {
    await adminApi.deleteTag(tag.id)
    await loadTaxonomy()
    notify('标签已删除')
  } catch (error) {
    handleError(error, '标签删除失败')
  }
}

const comments = ref<CommentItem[]>([])
const commentTotal = ref(0)
const commentTab = ref<CommentTab>('pending')
const commentsLoading = ref(false)
const commentsError = ref('')
const commentBusyID = ref(0)
const commentPage = ref(1)
const commentPageSize = 30
const commentPageCount = computed(() => Math.max(1, Math.ceil(commentTotal.value / commentPageSize)))

let commentsRequestID = 0
const loadComments = async () => {
  // 切换标签页与翻页两个 watcher 可能同时触发；用请求序号丢弃过期响应，
  // 避免「已公开」的旧响应覆盖刚切到的「待审核」列表。
  const requestID = ++commentsRequestID
  commentsLoading.value = true
  commentsError.value = ''
  cancelReply()
  try {
    const data = await adminApi.comments(commentTab.value, commentPage.value, commentPageSize)
    if (requestID !== commentsRequestID) return
    comments.value = data.items
    commentTotal.value = data.total
  } catch (error) {
    if (requestID !== commentsRequestID) return
    commentsError.value = error instanceof ApiError ? error.message : '评论加载失败'
    if (error instanceof ApiError && error.status === 401) handleError(error, '')
  } finally {
    if (requestID === commentsRequestID) commentsLoading.value = false
  }
}
// 审核/删除后当前页可能变空，自动回退到上一页。
// 改页码由 watch(commentPage) 负责重新加载，避免这里重复发请求。
const refreshCommentsAfterAction = async () => {
  await loadComments()
  if (!comments.value.length && commentPage.value > 1) {
    commentPage.value -= 1
  }
  void loadStats()
}
watch(commentTab, () => {
  commentPage.value = 1
  if (activeView.value === 'comments') void loadComments()
})
watch(commentPage, () => {
  if (activeView.value === 'comments') void loadComments()
})
const replyTargetID = ref(0)
const replyDraft = ref('')
const replySaving = ref(false)

const openReply = (comment: CommentItem) => {
  replyTargetID.value = comment.id
  replyDraft.value = ''
}
const cancelReply = () => {
  replyTargetID.value = 0
  replyDraft.value = ''
}
const submitAdminReply = async (comment: CommentItem) => {
  const content = replyDraft.value.trim()
  if (!content) return
  replySaving.value = true
  try {
    await adminApi.replyComment(comment.id, content)
    notify('官方回复已发布，前台将在该楼层顶部展示')
    cancelReply()
    await refreshCommentsAfterAction()
  } catch (error) {
    handleError(error, '回复失败')
  } finally {
    replySaving.value = false
  }
}

const moderateComment = async (comment: CommentItem, status: 1 | 2) => {
  commentBusyID.value = comment.id
  try {
    await adminApi.moderateComment(comment.id, status)
    notify(status === 1 ? '评论已通过审核' : '评论已拒绝')
    await refreshCommentsAfterAction()
  } catch (error) {
    handleError(error, '评论审核失败')
  } finally {
    commentBusyID.value = 0
  }
}
const deleteComment = async (comment: CommentItem) => {
  if (!window.confirm('确定永久删除这条评论及其回复？')) return
  commentBusyID.value = comment.id
  try {
    await adminApi.deleteComment(comment.id)
    await refreshCommentsAfterAction()
    notify('评论已删除')
  } catch (error) {
    handleError(error, '评论删除失败')
  } finally {
    commentBusyID.value = 0
  }
}

const attachments = ref<Attachment[]>([])
const attachmentTutorials = ref<TutorialSummary[]>([])
const attachmentTutorialID = ref(0)
const attachmentsLoading = ref(false)
const attachmentUploading = ref(false)
const attachmentDragging = ref(false)
const attachmentInput = ref<HTMLInputElement>()
const loadAttachments = async () => {
  attachmentsLoading.value = true
  try {
    const [files, tutorialsData] = await Promise.all([
      adminApi.attachments(),
      adminApi.tutorials({ page_size: 100 }),
    ])
    attachments.value = files
    attachmentTutorials.value = tutorialsData.items
    if (!attachmentTutorialID.value) attachmentTutorialID.value = tutorialsData.items[0]?.id ?? 0
    // 教程超过 100 篇时分页拉取剩余部分，否则新教程无法被选作附件关联对象。
    const total = tutorialsData.total
    const loaded = tutorialsData.items.length
    if (total > loaded) {
      const pageCount = Math.ceil(total / 100)
      const rest = await Promise.all(
        Array.from({ length: pageCount - 1 }, (_, index) => adminApi.tutorials({ page_size: 100, page: index + 2 })),
      )
      attachmentTutorials.value = [...tutorialsData.items, ...rest.flatMap((page) => page.items)]
    }
  } catch (error) {
    handleError(error, '附件数据加载失败')
  } finally {
    attachmentsLoading.value = false
  }
}
const uploadAttachmentFile = async (file: File) => {
  if (!attachmentTutorialID.value) {
    notify('请先选择关联教程')
    return
  }
  attachmentUploading.value = true
  try {
    await adminApi.uploadAttachment(attachmentTutorialID.value, file)
    await loadAttachments()
    notify('附件已上传')
  } catch (error) {
    handleError(error, '附件上传失败')
  } finally {
    attachmentUploading.value = false
  }
}
const uploadAttachment = (event: Event) => {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) void uploadAttachmentFile(file)
}
const dropAttachment = (event: DragEvent) => {
  attachmentDragging.value = false
  const file = event.dataTransfer?.files?.[0]
  if (file) void uploadAttachmentFile(file)
}
const deleteAttachment = async (attachment: Attachment) => {
  if (!window.confirm(`删除附件“${attachment.name}”？`)) return
  try {
    await adminApi.deleteAttachment(attachment.id)
    attachments.value = attachments.value.filter((item) => item.id !== attachment.id)
    notify('附件已删除')
  } catch (error) {
    handleError(error, '附件删除失败')
  }
}
const attachmentURL = (id: number) => adminApi.attachmentURL(id)

const maxDaily = computed(() => Math.max(1, ...(stats.value?.daily_views.map((item) => item.views) ?? [0])))
const dailyTotal = computed(() => stats.value?.daily_views.reduce((sum, item) => sum + item.views, 0) ?? 0)
const barHeight = (value: number) => `${Math.max(4, Math.round((value / maxDaily.value) * 100))}%`
const commentStatusLabel = (status: number) => status === 1 ? '已公开' : status === 2 ? '已拒绝' : '待审核'

const confirmDiscardEditor = () => {
  if (activeView.value !== 'editor' || !editorDirty.value) return true
  return window.confirm('当前教程有未保存的修改，确定离开并放弃这些修改吗？')
}

const credentialsForm = reactive({ current_password: '', username: '', new_password: '', confirm_password: '' })
const credentialsSaving = ref(false)
const credentialsError = ref('')

const openSettings = () => {
  credentialsForm.username = session.value?.admin.username ?? ''
  credentialsForm.current_password = ''
  credentialsForm.new_password = ''
  credentialsForm.confirm_password = ''
  credentialsError.value = ''
}

const submitCredentials = async () => {
  credentialsError.value = ''
  const username = credentialsForm.username.trim()
  if (!credentialsForm.current_password) {
    credentialsError.value = '请输入当前密码以确认身份'
    return
  }
  if (username.length < 3) {
    credentialsError.value = '账号至少需要 3 个字符'
    return
  }
  if (credentialsForm.new_password && credentialsForm.new_password !== credentialsForm.confirm_password) {
    credentialsError.value = '两次输入的新密码不一致'
    return
  }
  if (username === session.value?.admin.username && !credentialsForm.new_password) {
    credentialsError.value = '账号和新密码都没有变化'
    return
  }
  credentialsSaving.value = true
  try {
    const result = await adminApi.updateCredentials({
      current_password: credentialsForm.current_password,
      username,
      new_password: credentialsForm.new_password,
    })
    if (session.value) session.value.admin = result.admin
    credentialsForm.username = result.admin.username
    credentialsForm.current_password = ''
    credentialsForm.new_password = ''
    credentialsForm.confirm_password = ''
    notify(result.password_set ? '账号与密码已更新，其他登录设备已失效' : '管理员账号已更新')
  } catch (error) {
    if (error instanceof ApiError && error.status === 401 && error.code !== 'invalid_current_password') {
      void router.replace({ name: 'admin-login' })
      return
    }
    credentialsError.value = error instanceof ApiError ? error.message : '保存失败，请稍后重试'
  } finally {
    credentialsSaving.value = false
  }
}

const switchView = async (view: AdminView) => {
  if (view === 'editor') {
    if (!confirmDiscardEditor()) return
    sidebarOpen.value = false
    await resetEditor()
    return
  }
  if (!confirmDiscardEditor()) return
  sidebarOpen.value = false
  activeView.value = view
  if (view === 'dashboard') void loadStats()
  if (view === 'articles') void loadArticles()
  if (view === 'taxonomy') void loadTaxonomy()
  if (view === 'comments') void loadComments()
  if (view === 'attachments') void loadAttachments()
  if (view === 'settings') openSettings()
}
const logout = async () => {
  if (!confirmDiscardEditor()) return
  const wasDirty = editorDirty.value
  editorDirty.value = false
  try {
    await adminApi.logout()
  } catch (error) {
    editorDirty.value = wasDirty
    notify(error instanceof ApiError ? `退出失败：${error.message}` : '退出失败，请稍后重试')
    return
  }
  await router.replace({ name: 'admin-login' })
}
const startNewTutorial = async () => {
  await resetEditor()
}
const beforeUnload = (event: BeforeUnloadEvent) => {
  if (activeView.value !== 'editor' || !editorDirty.value) return
  event.preventDefault()
  event.returnValue = ''
}
onBeforeRouteLeave(() => confirmDiscardEditor())

onMounted(async () => {
  setSEO({ title: '内容管理 · 栈引', description: '栈引内容管理后台', robots: 'noindex,nofollow' })
  window.addEventListener('beforeunload', beforeUnload)
  await loadSession()
  await Promise.all([loadStats(), loadTaxonomy()])
  resetCategoryDraft()
  document.addEventListener('selectionchange', refreshFormatState)
  window.addEventListener('scroll', updateToolbarStuck, { passive: true })
  updateToolbarStuck()
})
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', beforeUnload)
  document.removeEventListener('selectionchange', refreshFormatState)
  window.removeEventListener('scroll', updateToolbarStuck)
})
</script>

<template>
  <div class="admin-shell">
    <aside class="admin-sidebar" :class="{ open: sidebarOpen }">
      <div class="admin-brand"><BrandLogo inverse /><span>内容管理</span></div>
      <nav class="admin-nav" aria-label="后台导航">
        <span class="admin-nav-label">工作区</span>
        <button v-for="item in navItems" :key="item.id" type="button" :class="{ active: activeView === item.id }" @click="switchView(item.id)">
          <component :is="item.icon" :size="18" /><span>{{ item.label }}</span><b v-if="item.id === 'comments' && stats?.pending_comments">{{ stats.pending_comments }}</b>
        </button>
      </nav>
      <div class="admin-sidebar-bottom">
        <RouterLink to="/"><ArrowLeft :size="17" />返回网站</RouterLink>
        <div class="admin-user"><span>{{ session ? initials(session.admin.username) : '栈' }}</span><button class="admin-user-name" type="button" @click="switchView('settings')"><strong>{{ session?.admin.username || '管理员' }}</strong><small>账号与密码</small></button><button type="button" aria-label="退出登录" @click="logout"><LogOut :size="17" /></button></div>
      </div>
    </aside>

    <main class="admin-main">
      <header class="admin-topbar">
        <button class="admin-menu" type="button" aria-label="打开后台菜单" @click="sidebarOpen = !sidebarOpen"><Menu :size="21" /></button>
        <div class="admin-breadcrumb"><span>栈引</span><ChevronDown :size="14" /><strong>{{ navItems.find(item => item.id === activeView)?.label }}</strong></div>
        <div><button type="button" aria-label="通知" class="admin-notification" @click="switchView('comments')"><Bell :size="19" /><i v-if="stats?.pending_comments"></i></button><span class="admin-status"><i></i>API 已连接</span></div>
      </header>

      <div class="admin-content">
        <div class="admin-page-heading"><div><InkText tag="h1" :key="activeView" :text="viewTitles[activeView][0]" /><p>{{ viewTitles[activeView][1] }}</p></div><button v-if="activeView === 'articles'" class="button admin-primary" type="button" @click="startNewTutorial"><Plus :size="17" />新建教程</button></div>

        <template v-if="activeView === 'dashboard'">
          <section class="stats-grid">
            <article><span>已发布教程<FileText :size="18" /></span><strong>{{ statsLoading ? '—' : stats?.published ?? 0 }}</strong><small>{{ stats?.drafts ?? 0 }} 篇草稿待完善</small></article>
            <article><span>累计阅读<Eye :size="18" /></span><strong>{{ statsLoading ? '—' : formatCount(stats?.views ?? 0) }}</strong><small>仅统计已发布教程</small></article>
            <article><span>收到点赞<CheckCircle2 :size="18" /></span><strong>{{ statsLoading ? '—' : formatCount(stats?.likes ?? 0) }}</strong><small>按访客去重</small></article>
            <article class="pending-stat"><span>待审评论<MessageCircle :size="18" /></span><strong>{{ statsLoading ? '—' : String(stats?.pending_comments ?? 0).padStart(2, '0') }}</strong><button type="button" @click="switchView('comments')">现在处理<ArrowLeft :size="15" /></button></article>
          </section>
          <section class="dashboard-grid">
            <div class="admin-panel traffic-panel">
              <div class="panel-heading"><div><h2>近 7 日阅读</h2><p>按日期统计的教程打开次数</p></div><span>总计 {{ dailyTotal }}</span></div>
              <div class="bar-chart" aria-label="近七日阅读柱状图">
                <div v-for="item in stats?.daily_views ?? []" :key="item.date" class="bar-column"><span class="bar-value">{{ item.views }}</span><i :style="{ height: barHeight(item.views) }"></i><small>{{ item.date.slice(5) }}</small></div>
                <div v-if="!stats?.daily_views.length" class="chart-empty">暂无阅读数据</div>
              </div>
            </div>
            <div class="admin-panel quick-panel"><div class="panel-heading"><div><h2>快捷操作</h2><p>常用的内容工作</p></div></div><button type="button" @click="switchView('editor')"><Pencil :size="19" /><span><strong>写一篇教程</strong><small>从空白草稿开始</small></span><Plus :size="17" /></button><button type="button" @click="switchView('comments')"><MessageCircle :size="19" /><span><strong>处理待审评论</strong><small>{{ stats?.pending_comments ?? 0 }} 条等待处理</small></span><Plus :size="17" /></button><button type="button" @click="switchView('taxonomy')"><Tag :size="19" /><span><strong>整理分类标签</strong><small>优化内容导航</small></span><Plus :size="17" /></button></div>
          </section>
          <section class="admin-panel recent-panel"><div class="panel-heading"><div><h2>最近更新</h2><p>最近编辑与发布的教程</p></div><button type="button" @click="switchView('articles')">查看全部</button></div><div v-if="stats?.recent.length" class="recent-row" v-for="item in stats.recent" :key="item.id"><span class="recent-index">{{ String(item.id).padStart(2, '0') }}</span><div><strong>{{ item.title }}</strong><small>{{ item.category.name }} · 更新于 {{ formatDate(item.updated_at) }}</small></div><span><Eye :size="14" />{{ formatCount(item.views) }}</span><button type="button" aria-label="编辑教程" @click="editTutorial(item.id)"><Pencil :size="16" /></button></div><div v-else class="admin-empty small-empty">还没有教程，先写第一篇吧。</div></section>
        </template>

        <template v-else-if="activeView === 'articles'">
          <section class="admin-panel table-panel">
            <div class="table-toolbar"><label class="admin-search"><Search :size="17" /><input v-model="articleQuery" placeholder="搜索教程标题…" /></label><div><select v-model="articleStatus" aria-label="发布状态"><option value="">全部状态</option><option value="published">已发布</option><option value="draft">草稿</option></select><select v-model="articleCategory" aria-label="分类"><option value="">全部分类</option><option v-for="category in categories" :key="category.id" :value="category.name">{{ category.name }}</option></select></div></div>
            <div v-if="articlesLoading" class="admin-loading"><LoaderCircle class="spin" :size="20" />正在加载教程</div>
            <div v-else-if="articlesError" class="admin-empty"><X :size="30" /><h3>教程列表加载失败</h3><p>{{ articlesError }}</p><button class="button admin-primary" type="button" @click="loadArticles">重试</button></div>
            <div v-else-if="articles.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>教程</th><th>分类</th><th>状态</th><th>数据</th><th>更新时间</th><th>操作</th></tr></thead><tbody><tr v-for="item in articles" :key="item.id"><td><span class="table-file-icon"><FileText :size="19" /></span><div><strong>{{ item.title }}</strong><small>ID: {{ String(item.id).padStart(4, '0') }} · {{ item.read_time }} 分钟</small></div></td><td>{{ item.category.name }}</td><td><span :class="item.status === 1 ? 'status-published' : 'status-draft'"><i></i>{{ item.status === 1 ? '已发布' : '草稿' }}</span></td><td><span class="table-data"><Eye :size="14" />{{ formatCount(item.views) }}<Heart :size="14" />{{ item.likes }}<MessageCircle :size="14" />{{ item.comments_count }}</span></td><td>{{ formatDate(item.updated_at) }}</td><td><button type="button" aria-label="编辑" @click="editTutorial(item.id)"><Pencil :size="16" /></button><button type="button" aria-label="删除" class="danger-action" @click="deleteTutorial(item)"><Trash2 :size="16" /></button></td></tr></tbody></table></div>
            <div v-else class="admin-empty"><FileText :size="32" /><h3>没有匹配的教程</h3><p>调整筛选条件，或者新建一篇教程。</p></div>
            <div class="table-footer">共 {{ articleTotal }} 篇教程 <div><button type="button" :disabled="articlePage <= 1" @click="articlePage--; loadArticles()">上一页</button><button class="active" type="button">{{ articlePage }}</button><button type="button" :disabled="articlePage * 20 >= articleTotal" @click="articlePage++; loadArticles()">下一页</button></div></div>
          </section>
        </template>

        <template v-else-if="activeView === 'editor'">
          <div v-if="editorLoading" class="admin-panel admin-loading editor-loading"><LoaderCircle class="spin" :size="22" />正在加载教程内容</div>
          <div v-else class="editor-layout">
            <section class="admin-panel editor-panel">
              <label class="editor-title-label"><span>教程标题</span><input v-model="editorForm.title" maxlength="120" placeholder="用一句话说明这篇教程解决什么问题" /></label>
              
              <label class="editor-summary-label"><span>内容摘要</span><textarea v-model="editorForm.summary" rows="3" maxlength="500" placeholder="用于列表和搜索结果中的简短介绍"></textarea></label>
              <div class="rich-editor">
                <div ref="toolbar" class="editor-toolbar" :class="{ 'tip-below': toolbarStuck }" aria-label="富文本编辑工具栏">
                  <select aria-label="段落样式" @change="exec('formatBlock', ($event.target as HTMLSelectElement).value)"><option value="<p>">正文</option><option value="<h2>">大标题（一级目录）</option><option value="<h3>">中标题（二级目录）</option><option value="<h4>">小标题（三级目录）</option></select>
                  <select aria-label="字号" @change="exec('fontSize', ($event.target as HTMLSelectElement).value)"><option value="3">16px</option><option value="4">18px</option><option value="5">22px</option><option value="6">28px</option></select>
                  <select aria-label="字重" @change="wrapSelectionClass(($event.target as HTMLSelectElement).value); ($event.target as HTMLSelectElement).value=''"><option value="">字重</option><option value="font-medium">中等</option><option value="font-semibold">半粗</option><option value="font-bold">加粗</option></select><select class="toc-inline" aria-label="左侧目录显示" title="读者看到的文章左侧目录" v-model.number="editorForm.toc_depth"><option :value="3">目录：显示</option><option :value="0">目录：关闭</option></select>
                  <span class="toolbar-sep"></span><button type="button" @mousedown.prevent data-tip="加粗 Ctrl+B" aria-label="加粗" :class="{ active: formatState.bold }" @click="exec('bold')"><Bold :size="17" /></button><button type="button" @mousedown.prevent data-tip="斜体 Ctrl+I" aria-label="斜体" :class="{ active: formatState.italic }" @click="exec('italic')"><Italic :size="17" /></button><button type="button" @mousedown.prevent data-tip="下划线 Ctrl+U" aria-label="下划线" :class="{ active: formatState.underline }" @click="exec('underline')"><Underline :size="17" /></button><button type="button" @mousedown.prevent data-tip="无序列表" aria-label="无序列表" :class="{ active: formatState.list }" @click="exec('insertUnorderedList')"><List :size="17" /></button><span class="callout-colors" role="group" aria-label="插入颜色区块"><button v-for="tone in calloutTones" :key="tone.key" type="button" @mousedown.prevent class="callout-swatch" :class="`tone-${tone.key}`" :data-tip="tone.tip" :aria-label="tone.tip" @click="insertCallout(tone.key)"><i></i></button></span><button type="button" @mousedown.prevent data-tip="代码块（命令、配置、报错信息）" aria-label="代码块" @click="insertCodeBlock"><Code2 :size="17" /></button><button type="button" @mousedown.prevent data-tip="插入链接" aria-label="插入链接" @click="insertLink"><Link2 :size="17" /></button><button type="button" @mousedown.prevent data-tip="插入图片（JPG/PNG，自动压缩）" aria-label="插入图片" :disabled="uploadingEditorImage" @click="chooseEditorImage"><LoaderCircle v-if="uploadingEditorImage" class="spin" :size="17" /><ImageIcon v-else :size="17" /></button>
                  <input id="editor-image-input" ref="editorImageInput" type="file" accept="image/jpeg,image/png" hidden @change="uploadEditorImage" />
                </div>
                <div ref="editor" class="editor-canvas" contenteditable="true" spellcheck="false" @keydown="onEditorKeydown" @input="syncEditorState" @paste.prevent="$event.clipboardData?.getData('text/plain') && exec('insertText', $event.clipboardData.getData('text/plain'))"></div>
                <div class="editor-status"><span>{{ editingID ? `教程 ID ${editingID}` : '尚未保存的新教程' }}</span><span>{{ editorTextLength }} 个可见字符</span></div>
              </div>
            </section>
            <aside class="editor-settings">
              <section class="admin-panel editor-outline">
                <div class="outline-head">
                  <div><h2>读者看到的目录 <em>在这里设置</em></h2><p>点每一行右侧的按钮，决定它进目录时是「父级」还是「子级」，或者干脆「不进」。和正文里用的是大标题还是小标题无关。</p></div><span class="outline-count">{{ outline.filter((item) => item.level > 0).length }} / {{ outline.length }} 项进目录</span>
                </div>
                <div class="outline-preview" aria-hidden="true">
                  <span class="outline-preview-label">读者端效果</span>
                  <div class="outline-preview-body">
                    <template v-for="(item, index) in outline" :key="`p-${index}`">
                      <div v-if="item.level === 1" class="preview-parent"><b>{{ String(outline.slice(0, index + 1).filter((row) => row.level === 1).length).padStart(2, '0') }}</b>{{ item.text || '（空标题）' }}</div>
                      <div v-else-if="item.level === 2" class="preview-child">· {{ item.text || '（空标题）' }}</div>
                    </template>
                    <p v-if="!outline.some((item) => item.level > 0)" class="preview-empty">还没有任何项进目录</p>
                  </div>
                </div>
                <ol class="outline-list">
                  <li v-for="(item, index) in outline" :key="index" :class="item.level ? `lv${item.level}` : 'lv0'">
                    <div class="outline-row">
                      <button type="button" class="outline-jump" @mousedown.prevent @click="jumpToOutline(index)">
                        <small>{{ String(index + 1).padStart(2, '0') }}</small>
                        <span>{{ item.text || '（空标题）' }}</span>
                      </button>
                      <div class="outline-level" role="group" :aria-label="`${item.text || '空标题'}的目录层级`">
                        <button type="button" :class="{ active: item.level === 1 }" @click="setOutlineLevel(index, 1)">父级</button>
                        <button type="button" :class="{ active: item.level === 2 }" @click="setOutlineLevel(index, 2)">子级</button>
                        <button type="button" :class="{ active: item.level === 0 }" @click="setOutlineLevel(index, 0)">不进</button>
                      </div>
                    </div>
                  </li>
                </ol>
                <p v-if="!outline.length" class="outline-empty">先在正文里用「大标题 / 中标题 / 小标题」分节，保存后这里会出现每一行，由你指定谁进目录。</p>
              </section>
              <section class="admin-panel"><div class="panel-heading"><h2>发布设置</h2><span :class="editorForm.status === 1 ? 'status-published' : 'draft-badge'">{{ editorForm.status === 1 ? '已发布' : '草稿' }}</span></div><label class="toc-select-label"><span class="toc-label-title">文章左侧目录</span><select v-model.number="editorForm.toc_depth"><option :value="3">显示（按你设置的父级/子级）</option><option :value="0">不显示</option></select><small>层级在右侧「读者看到的目录」里逐个指定；这里只控制整篇显示或隐藏目录</small></label><label>内容分类<select v-model.number="editorForm.category_id"><option v-for="category in categories" :key="category.id" :value="category.id">{{ category.name }}</option></select></label><div class="editor-tags"><span>内容标签</span><button v-for="tag in tags" :key="tag.id" type="button" :class="{ selected: editorForm.tag_ids.includes(tag.id) }" @click="toggleEditorTag(tag.id)">{{ tag.name }}</button></div><label>封面图<button class="cover-upload" type="button" :disabled="uploadingCover" @click="chooseCover"><img v-if="editorForm.cover_url" :src="editorForm.cover_url" alt="封面预览" /><template v-else><LoaderCircle v-if="uploadingCover" class="spin" :size="20" /><Upload v-else :size="20" /><span>{{ uploadingCover ? '上传中' : '上传封面' }}</span><small>JPG/PNG，自动生成多尺寸</small></template></button><input id="cover-image-input" ref="coverInput" type="file" accept="image/jpeg,image/png" hidden @change="uploadCover" /></label><label class="feature-check"><input v-model="editorForm.featured" type="checkbox" />设为精选教程（发布后生效）</label><div class="publish-actions"><button v-if="editorForm.status === 1" type="button" class="danger-action" :disabled="saving" @click="unpublishTutorial"><LoaderCircle v-if="saving && savingStatus === 0" class="spin" :size="15" />转为草稿</button><button type="button" :disabled="saving" @click="saveTutorial(0)"><LoaderCircle v-if="saving && savingStatus === 0 && !unpublishing" class="spin" :size="15" />保存</button><button class="admin-primary" type="button" :disabled="saving" @click="saveTutorial(1)"><LoaderCircle v-if="saving && savingStatus === 1" class="spin" :size="15" />{{ editorForm.status === 1 ? '更新发布' : '发布教程' }}</button></div></section>
              <section class="admin-panel editor-attachments"><div class="panel-heading"><h2>教程附件</h2><span>{{ editorAttachments.length }} 个</span></div><div class="editor-attachment-list"><article v-for="file in editorAttachments" :key="file.id"><FileArchive :size="18" /><div><strong>{{ file.name }}</strong><small>{{ formatBytes(file.size_bytes) }}</small></div><button type="button" aria-label="删除附件" @click="deleteEditorAttachment(file)"><Trash2 :size="15" /></button></article><p v-if="!editorAttachments.length">保存教程后即可上传附件。</p></div><button class="editor-upload-button" type="button" :disabled="uploadingEditorAttachment || !editingID" @click="editorAttachmentInput?.click()"><LoaderCircle v-if="uploadingEditorAttachment" class="spin" :size="16" /><Upload v-else :size="16" />{{ editingID ? '上传 ZIP / PDF / 配置文件' : '请先保存教程' }}</button><input id="editor-attachment-input" ref="editorAttachmentInput" type="file" accept=".zip,.pdf,.txt,.md,.conf,.json,.yaml,.yml,.gz" hidden @change="uploadEditorAttachment" /></section>
              <section class="admin-panel editor-tip"><ShieldCheck :size="20" /><div><strong>发布前检查</strong><p>正文图片会自动压缩并生成多尺寸；发布后评论仍需管理员审核。</p></div></section>
            </aside>
          </div>
        </template>

        <template v-else-if="activeView === 'taxonomy'">
          <div class="taxonomy-grid">
            <section class="admin-panel">
              <div class="panel-heading"><div><h2>内容分类</h2><p>分类下有教程时不能删除</p></div><button type="button" @click="resetCategoryDraft"><Plus :size="16" />新增分类</button></div>
              <form class="category-inline-form" @submit.prevent="saveCategory"><input v-model="categoryDraft.name" maxlength="40" placeholder="分类名称" /><input v-model="categoryDraft.description" maxlength="160" placeholder="一句话描述（可选）" /><input v-model.number="categoryDraft.sort_order" type="number" min="-10000" max="10000" aria-label="排序值" /><button class="admin-primary" type="submit" :disabled="categorySaving"><LoaderCircle v-if="categorySaving" class="spin" :size="15" />{{ categoryDraft.id ? '保存修改' : '添加分类' }}</button><button v-if="categoryDraft.id" type="button" @click="resetCategoryDraft">取消</button></form>
              <div v-if="taxonomyLoading" class="admin-loading"><LoaderCircle class="spin" :size="20" />正在加载</div>
              <div v-else class="category-admin-row" v-for="(category, index) in categories" :key="category.id"><span>{{ String(index + 1).padStart(2, '0') }}</span><FolderOpen :size="18" /><strong>{{ category.name }}</strong><small>{{ category.count ?? 0 }} 篇教程</small><button type="button" aria-label="编辑分类" @click="editCategory(category)"><Pencil :size="16" /></button><button type="button" aria-label="删除分类" class="danger-action" @click="deleteCategory(category)"><Trash2 :size="16" /></button></div>
            </section>
            <section class="admin-panel"><div class="panel-heading"><div><h2>标签管理</h2><p>标签用于跨分类查找内容</p></div><span>{{ tags.length }} 个</span></div><form class="tag-add-form" @submit.prevent="addTag"><input v-model="newTagName" maxlength="32" placeholder="输入新标签名称" /><button class="admin-primary" type="submit" :disabled="!newTagName.trim()"><Plus :size="16" />添加标签</button></form><div class="tag-cloud"><span v-for="tag in tags" :key="tag.id">{{ tag.name }}<button type="button" aria-label="重命名标签" @click="renameTag(tag)"><Pencil :size="12" /></button><button type="button" aria-label="删除标签" @click="deleteTag(tag)"><X :size="13" /></button></span></div></section>
          </div>
        </template>

        <template v-else-if="activeView === 'comments'">
          <section class="admin-panel comments-admin-panel">
            <div class="comment-tabs"><button type="button" :class="{ active: commentTab === 'pending' }" @click="commentTab = 'pending'">待审核 <b>{{ stats?.pending_comments ?? 0 }}</b></button><button type="button" :class="{ active: commentTab === 'published' }" @click="commentTab = 'published'">已公开</button><button type="button" :class="{ active: commentTab === 'rejected' }" @click="commentTab = 'rejected'">已拒绝</button></div>
            <div v-if="commentsLoading" class="admin-loading"><LoaderCircle class="spin" :size="20" />正在加载评论</div>
            <div v-else-if="commentsError" class="admin-empty"><X :size="30" /><h3>评论加载失败</h3><p>{{ commentsError }}</p><button class="button admin-primary" type="button" @click="loadComments">重试</button></div>
            <div v-else-if="comments.length" class="moderation-list"><article v-for="comment in comments" :key="comment.id"><div class="default-avatar"><img v-if="comment.avatar_url" :src="comment.avatar_url" :alt="`${comment.name}的头像`" loading="lazy" /><span v-else>{{ initials(comment.name) }}</span></div><div class="moderation-body"><div><strong>{{ comment.name }}</strong><span v-if="comment.is_admin" class="admin-badge">管理员</span><span><Clock3 :size="13" />{{ formatDateTime(comment.created_at) }}</span><span class="comment-tutorial">评论于《{{ comment.tutorial }}》</span><span class="comment-status">{{ commentStatusLabel(comment.status) }}</span></div><p>{{ comment.content }}</p><small>IP 已脱敏 · QQ 信息从未写入公开评论数据</small><div v-if="replyTargetID === comment.id" class="admin-reply-box"><textarea v-model="replyDraft" rows="3" maxlength="500" placeholder="以管理员身份公开回复这条主楼，发布后固定显示在其回复区最顶上"></textarea><div><button class="button admin-primary" type="button" :disabled="replySaving || !replyDraft.trim()" @click="submitAdminReply(comment)"><LoaderCircle v-if="replySaving" class="spin" :size="15" /><CheckCircle2 v-else :size="15" />{{ replySaving ? '发布中' : '发布回复' }}</button><button type="button" :disabled="replySaving" @click="cancelReply">取消</button></div></div></div><div class="moderation-actions"><button v-if="comment.status !== 1" class="approve-button" type="button" :disabled="commentBusyID === comment.id" @click="moderateComment(comment, 1)"><Check :size="16" />通过</button><button v-if="comment.status === 1 && !comment.parent_id" type="button" :disabled="commentBusyID === comment.id" @click="openReply(comment)">官方回复</button><button v-if="comment.status !== 2" type="button" :disabled="commentBusyID === comment.id" @click="moderateComment(comment, 2)">拒绝</button><button class="delete-button" type="button" :disabled="commentBusyID === comment.id" @click="deleteComment(comment)"><Trash2 :size="16" />删除</button></div></article></div>
            <div v-else class="admin-empty"><CheckCircle2 :size="34" /><h3>这里已经处理完了</h3><p>当前没有{{ commentTab === 'pending' ? '待审核' : commentTab === 'published' ? '已公开' : '已拒绝' }}评论。</p></div>
            <div v-if="!commentsLoading && !commentsError && comments.length && commentTotal > commentPageSize" class="admin-pagination">
              <button type="button" :disabled="commentPage <= 1" @click="commentPage--">上一页</button>
              <span>第 {{ commentPage }} / {{ commentPageCount }} 页 · 共 {{ commentTotal }} 条</span>
              <button type="button" :disabled="commentPage >= commentPageCount" @click="commentPage++">下一页</button>
            </div>
          </section>
        </template>

        <template v-else-if="activeView === 'attachments'">
          <section class="admin-panel attachment-admin-panel">
            <div class="attachment-controls"><label>关联教程<select v-model.number="attachmentTutorialID"><option v-for="tutorial in attachmentTutorials" :key="tutorial.id" :value="tutorial.id">{{ tutorial.title }}</option></select></label><span>文件仅通过受控下载接口提供，不直接暴露存储路径。</span></div>
            <button class="attachment-upload-zone" :class="{ dragging: attachmentDragging }" type="button" :disabled="attachmentUploading" @click="attachmentInput?.click()" @dragenter.prevent="attachmentDragging = true" @dragover.prevent="attachmentDragging = true" @dragleave.prevent="attachmentDragging = false" @drop.prevent="dropAttachment"><LoaderCircle v-if="attachmentUploading" class="spin" :size="28" /><Upload v-else :size="28" /><strong>{{ attachmentUploading ? '正在上传…' : '点击或拖拽文件到这里上传' }}</strong><span>支持 ZIP、PDF、TXT、MD、CONF、JSON、YAML、GZ · 单文件不超过 100 MB</span></button>
            <input id="attachment-file-input" ref="attachmentInput" type="file" accept=".zip,.pdf,.txt,.md,.conf,.json,.yaml,.yml,.gz" hidden @change="uploadAttachment" />
            <div v-if="attachmentsLoading" class="admin-loading"><LoaderCircle class="spin" :size="20" />正在加载附件</div>
            <div v-else class="attachment-list"><div class="attachment-list-header"><h2>全部附件</h2><span>{{ attachments.length }} 个文件</span></div><article v-for="file in attachments" :key="file.id"><span class="file-type"><FileArchive :size="22" /></span><div><strong>{{ file.name }}</strong><small>关联教程：{{ file.tutorial_name }}</small></div><span>{{ formatBytes(file.size_bytes) }}</span><span><Download :size="14" />{{ file.downloads }}</span><span>{{ formatDate(file.created_at) }}</span><a :href="attachmentURL(file.id)" aria-label="下载附件"><Download :size="16" /></a><button type="button" aria-label="删除附件" class="danger-action" @click="deleteAttachment(file)"><Trash2 :size="16" /></button></article></div>
          </section>
        </template>

        <template v-else-if="activeView === 'settings'">
          <div class="settings-grid">
            <section class="admin-panel settings-panel">
              <div class="panel-heading"><div><h2>登录凭据</h2><p>保存后立即生效，下次登录使用新的账号和密码</p></div></div>
              <form class="settings-form" @submit.prevent="submitCredentials">
                <label><span>当前密码 <small>必填，用于确认是本人操作</small></span><input v-model="credentialsForm.current_password" type="password" autocomplete="current-password" required /></label>
                <label><span>管理员账号 <small>3 到 64 个字符，不能包含空格</small></span><input v-model="credentialsForm.username" autocomplete="username" maxlength="64" required /></label>
                <label><span>新密码 <small>留空表示不修改，修改时至少 12 个字符</small></span><input v-model="credentialsForm.new_password" type="password" autocomplete="new-password" minlength="12" maxlength="72" /></label>
                <label><span>确认新密码 <small>与新密码保持一致</small></span><input v-model="credentialsForm.confirm_password" type="password" autocomplete="new-password" maxlength="72" /></label>
                <p v-if="credentialsError" class="settings-error" role="alert">{{ credentialsError }}</p>
                <div class="settings-actions"><button class="button admin-primary" type="submit" :disabled="credentialsSaving"><LoaderCircle v-if="credentialsSaving" class="spin" :size="16" /><ShieldCheck v-else :size="16" />{{ credentialsSaving ? '保存中' : '保存修改' }}</button><span>当前账号：{{ session?.admin.username }}</span></div>
              </form>
            </section>
            <aside class="admin-panel settings-note">
              <h2>几点说明</h2>
              <ul>
                <li>修改密码后，其他设备上的后台登录会立即失效，当前这个浏览器保持登录。</li>
                <li>账号修改成功后，下次登录请使用新账号。</li>
                <li>密码只保存不可逆哈希，系统无法找回，忘记后只能在服务器上重新设置。</li>
              </ul>
            </aside>
          </div>
        </template>
      </div>
    </main>
    <div v-if="sidebarOpen" class="sidebar-scrim" @click="sidebarOpen = false"></div>
    <Transition name="toast"><div v-if="toast" class="toast-message" role="status" aria-live="polite"><CheckCircle2 :size="18" />{{ toast }}</div></Transition>
  </div>
</template>
