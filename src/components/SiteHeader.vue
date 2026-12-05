<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { ArrowRight, Menu, Search, X } from 'lucide-vue-next'
import { publicApi } from '../lib/client'
import type { TutorialSummary } from '../lib/api'
import BrandLogo from './BrandLogo.vue'

const searchOpen = ref(false)
const menuOpen = ref(false)
const query = ref('')
const results = ref<TutorialSummary[]>([])
const searching = ref(false)
const searchError = ref('')
let debounceTimer: ReturnType<typeof setTimeout> | undefined
let controller: AbortController | undefined

const loadResults = async (keyword = '') => {
  controller?.abort()
  const current = new AbortController()
  controller = current
  searching.value = true
  searchError.value = ''
  try {
    const response = await publicApi.tutorials({ q: keyword.trim() || undefined, page_size: 4, sort: 'latest' }, current.signal)
    if (controller !== current) return
    results.value = response.items
  } catch (error) {
    if ((error as Error).name !== 'AbortError' && controller === current) {
      searchError.value = '搜索暂时不可用，请稍后重试'
      results.value = []
    }
  } finally {
    if (controller === current) searching.value = false
  }
}

const openSearch = () => {
  searchOpen.value = true
  query.value = ''
  document.body.style.overflow = 'hidden'
  void loadResults()
}
const closeSearch = () => {
  searchOpen.value = false
  document.body.style.overflow = ''
  controller?.abort()
  searching.value = false
}

watch(query, () => {
  if (!searchOpen.value) return
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => void loadResults(query.value), 260)
})

const onKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape') {
    if (searchOpen.value) closeSearch()
    menuOpen.value = false
  }
  if ((event.ctrlKey || event.metaKey) && event.key === 'k') {
    event.preventDefault()
    openSearch()
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  document.body.style.overflow = ''
  if (debounceTimer) clearTimeout(debounceTimer)
  controller?.abort()
})
</script>

<template>
  <header class="site-header">
    <div class="header-inner page-shell">
      <RouterLink to="/" class="logo-link"><BrandLogo /></RouterLink>
      <div class="header-actions">
        <button class="search-trigger" type="button" aria-label="搜索教程" @click="openSearch">
          <Search :size="17" /><span>搜索教程</span><kbd>Ctrl K</kbd>
        </button>
        <button class="mobile-menu-button" type="button" aria-label="打开菜单" @click="menuOpen = !menuOpen">
          <X v-if="menuOpen" :size="22" /><Menu v-else :size="22" />
        </button>
      </div>
    </div>
    <nav v-if="menuOpen" class="mobile-nav page-shell" aria-label="移动端导航">
      <RouterLink to="/" @click="menuOpen = false">全部教程</RouterLink>
    </nav>
  </header>

  <Teleport to="body">
    <div v-if="searchOpen" class="search-overlay" role="dialog" aria-modal="true" aria-label="搜索教程" @mousedown.self="closeSearch">
      <div class="search-dialog">
        <div class="search-input-row">
          <Search :size="22" />
          <input v-model="query" autofocus placeholder="搜索标题或摘要…" aria-label="搜索关键词" />
          <button type="button" aria-label="关闭搜索" @click="closeSearch"><X :size="20" /></button>
        </div>
        <div class="search-caption">{{ query ? `搜索“${query}”` : '最近更新' }}</div>
        <div v-if="searching" class="search-empty">正在搜索…</div>
        <div v-else-if="results.length" class="search-results">
          <RouterLink v-for="item in results" :key="item.id" :to="`/tutorial/${item.id}`" @click="closeSearch">
            <span class="search-result-index">{{ String(item.id).padStart(2, '0') }}</span>
            <span><strong>{{ item.title }}</strong><small>{{ item.category.name }} · {{ item.read_time }} 分钟阅读</small></span>
            <ArrowRight :size="18" />
          </RouterLink>
        </div>
        <div v-else class="search-empty">{{ searchError || '没有找到匹配教程，换个关键词试试。' }}</div>
        <div class="search-hint"><kbd>ESC</kbd> 关闭 <span>只检索已发布教程</span></div>
      </div>
    </div>
  </Teleport>
</template>
