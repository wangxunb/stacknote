<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowDown, ArrowUpRight, BookOpen, Clock3, Eye, LoaderCircle, MoveRight } from 'lucide-vue-next'
import SiteHeader from '../components/SiteHeader.vue'
import SiteFooter from '../components/SiteFooter.vue'
import TutorialCover from '../components/TutorialCover.vue'
import TutorialCard from '../components/TutorialCard.vue'
import InkText from '../components/InkText.vue'
import { publicApi } from '../lib/client'
import type { Category, SiteStats, TutorialSummary } from '../lib/api'
import { formatCount } from '../lib/format'
import { setSEO } from '../lib/seo'

const route = useRoute()
const router = useRouter()
const sort = ref<'latest' | 'popular' | 'views'>('latest')
const categories = ref<Category[]>([])
const tutorials = ref<TutorialSummary[]>([])
const featuredTutorial = ref<TutorialSummary | null>(null)
const stats = ref<SiteStats>({ tutorials: 0, views: 0, likes: 0, categories: 0 })
const total = ref(0)
const page = ref(1)
const pageSize = 12
const loading = ref(true)
const loadingMore = ref(false)
const refreshing = ref(false)
const error = ref('')
const bootstrapLoading = ref(true)
let listController: AbortController | undefined

const activeCategory = computed(() => typeof route.query.category === 'string' ? route.query.category : '全部')
// 精选来自 bootstrap（全站 is_featured 优先），不随分类筛选变化
const featured = computed(() => featuredTutorial.value)
const hasMore = computed(() => tutorials.value.length < total.value)

const loadBootstrap = async () => {
  bootstrapLoading.value = true
  try {
    const data = await publicApi.bootstrap()
    categories.value = data.categories
    stats.value = data.stats
    featuredTutorial.value = data.featured
  } catch {
    // Tutorial list surfaces the global error; navigation still remains usable.
  } finally {
    bootstrapLoading.value = false
  }
}

const loadTutorials = async (append = false) => {
  listController?.abort()
  const controller = new AbortController()
  listController = controller
  const requestedPage = append ? page.value : 1
  error.value = ''
  if (append) {
    loadingMore.value = true
  } else {
    page.value = 1
    // 切换分类时保留当前卡片，只做轻微淡化；清空列表会让页面高度瞬间塌陷，产生闪动
    if (tutorials.value.length) refreshing.value = true
    else loading.value = true
  }
  try {
    const data = await publicApi.tutorials({
      category: activeCategory.value === '全部' ? undefined : activeCategory.value,
      sort: sort.value,
      page: requestedPage,
      page_size: pageSize,
    }, controller.signal)
    if (listController !== controller) return
    tutorials.value = append ? [...tutorials.value, ...data.items] : data.items
    total.value = data.total
  } catch (requestError) {
    if ((requestError as Error).name !== 'AbortError' && listController === controller) {
      error.value = '教程加载失败，请检查网络后重试'
      if (append) page.value = Math.max(1, requestedPage - 1)
    }
  } finally {
    if (listController === controller) {
      loading.value = false
      loadingMore.value = false
      refreshing.value = false
    }
  }
}

const loadMore = async () => {
  if (loadingMore.value || loading.value || !hasMore.value) return
  page.value += 1
  await loadTutorials(true)
}

const setCategory = (name: string) => {
  router.replace({ query: name === '全部' ? {} : { category: name } })
}
const scrollToTutorials = () => document.querySelector('#tutorials')?.scrollIntoView({ behavior: 'smooth' })

watch(() => route.query.category, () => void loadTutorials(false))
watch(sort, () => void loadTutorials(false))
onMounted(() => {
  setSEO({
    title: '栈引 · 把搭建写清楚',
    description: '网站使用、源码部署与服务器运维的实用教程。每一篇都包含准备事项、具体操作和结果验证。',
    canonical: `${window.location.origin}/`,
  })
  void loadBootstrap()
  void loadTutorials(false)
})
onUnmounted(() => listController?.abort())
</script>

<template>
  <div class="site-page">
    <SiteHeader />
    <main>
      <section class="home-hero page-shell">
        <div class="hero-copy reveal-item">
          <div class="eyebrow"><span></span>实用教程 · 独立创作</div>
          <h1><InkText text="把复杂的搭建，" /><br /><em><InkText text="写成清楚的步骤。" :delay="180" /></em></h1>
          <p class="hero-description">网站使用、源码部署与服务器运维。<br />不省略关键步骤，让每一个操作都有着落。</p>
          <div class="hero-actions">
            <button class="button button-primary" type="button" @click="scrollToTutorials">开始阅读<ArrowDown :size="17" /></button>
            <RouterLink v-if="featured" class="text-link" :to="`/tutorial/${featured.id}`">查看本期精选<ArrowUpRight :size="17" /></RouterLink>
            <span v-else class="text-link text-link--disabled">查看本期精选<ArrowUpRight :size="17" /></span>
          </div>
          <div class="hero-proof">
            <div><strong>{{ bootstrapLoading ? '—' : stats.tutorials }}</strong><span>篇实用教程</span></div>
            <div><strong>{{ bootstrapLoading ? '—' : String(stats.categories).padStart(2, '0') }}</strong><span>个持续更新专题</span></div>
            <div><strong>0</strong><span>注册与阅读门槛</span></div>
          </div>
        </div>

        <RouterLink v-if="featured" :to="`/tutorial/${featured.id}`" class="hero-feature reveal-item" aria-label="阅读精选教程">
          <div class="feature-label"><span>本期精选</span><span>NO. {{ String(featured.id).padStart(3, '0') }}</span></div>
          <TutorialCover :tutorial="featured" />
          <div class="feature-content">
            <div class="feature-meta"><span>{{ featured.category.name }}</span><span><Clock3 :size="14" />{{ featured.read_time }} 分钟</span></div>
            <h2>{{ featured.title }}</h2>
            <div class="feature-bottom"><span>阅读全文</span><span class="feature-arrow"><MoveRight :size="22" /></span></div>
          </div>
        </RouterLink>
        <div v-else class="hero-feature hero-feature--empty reveal-item">
          <div class="feature-label"><span>本期精选</span><span>PREPARING</span></div>
          <div class="hero-feature-placeholder"><BookOpen :size="42" /><strong>内容正在整理</strong><span>第一篇教程发布后会出现在这里</span></div>
        </div>
      </section>

      <section class="tutorial-library page-shell" id="tutorials">
        <div class="section-heading">
          <div><InkText tag="h2" text="从一个问题出发" /></div>
          <p>每一篇都包含准备事项、具体操作和结果验证。</p>
        </div>
        <div class="library-toolbar">
          <div class="category-tabs" role="tablist" aria-label="教程分类">
            <button v-for="name in ['全部', ...categories.map(item => item.name)]" :key="name" type="button" :class="{ active: activeCategory === name }" @click="setCategory(name)">{{ name }}</button>
          </div>
          <div class="sort-tabs" aria-label="排序方式">
            <button type="button" :class="{ active: sort === 'latest' }" @click="sort = 'latest'">最新</button>
            <button type="button" :class="{ active: sort === 'popular' }" @click="sort = 'popular'">最受欢迎</button>
            <button type="button" :class="{ active: sort === 'views' }" @click="sort = 'views'">最多阅读</button>
          </div>
        </div>

        <div v-if="loading" class="tutorial-grid" aria-label="教程加载中">
          <div v-for="n in 3" :key="n" class="card-skeleton"><i class="skeleton-block"></i><div><i class="skeleton-block"></i><i class="skeleton-block"></i><i class="skeleton-block"></i></div></div>
        </div>
        <div v-else-if="error && !tutorials.length" class="empty-state"><BookOpen :size="32" /><h3>暂时没能加载教程</h3><p>{{ error }}</p><button class="button button-primary" type="button" @click="loadTutorials(false)">重新加载</button></div>
        <div v-else-if="tutorials.length" class="tutorial-grid" :class="{ 'is-refreshing': refreshing }">
          <TutorialCard v-for="tutorial in tutorials" :key="tutorial.id" :tutorial="tutorial" />
        </div>
        <div v-else class="empty-state"><BookOpen :size="32" /><h3>这个分类还没有教程</h3><p>换一个分类，或者稍后再来看看。</p></div>

        <p v-if="error && tutorials.length" class="list-inline-error">{{ error }}<button type="button" @click="loadTutorials(false)">重试</button></p>

        <div v-if="hasMore && !loading && !refreshing" class="load-more-wrap"><button class="button button-primary" type="button" :disabled="loadingMore" @click="loadMore"><LoaderCircle v-if="loadingMore" class="spin" :size="16" />{{ loadingMore ? '加载中' : '加载更多教程' }}</button></div>
        <div class="library-count">SHOWING {{ String(tutorials.length).padStart(2, '0') }} / {{ String(total).padStart(2, '0') }}</div>
      </section>

      <section class="manifesto page-shell">
        <span class="manifesto-mark">“</span>
        <p>教程的价值，不是告诉读者<em>我做到了</em>，<br />而是让读者也能<em>重新做到</em>。</p>
        <div><Eye :size="17" /><span>全站累计 {{ formatCount(stats.views) }} 次阅读</span></div>
      </section>
    </main>
    <SiteFooter />
  </div>
</template>
