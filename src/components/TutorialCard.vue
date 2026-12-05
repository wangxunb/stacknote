<script setup lang="ts">
import { ArrowUpRight, Eye, Heart } from 'lucide-vue-next'
import type { TutorialSummary } from '../lib/api'
import { formatCount, formatDate } from '../lib/format'
import TutorialCover from './TutorialCover.vue'

defineProps<{ tutorial: TutorialSummary }>()
</script>

<template>
  <article class="tutorial-card">
    <RouterLink :to="`/tutorial/${tutorial.id}`" class="card-link" :aria-label="`阅读：${tutorial.title}`">
      <TutorialCover :tutorial="tutorial" compact />
      <div class="card-body">
        <div class="card-kicker">
          <span>{{ tutorial.category.name }}</span>
          <span>{{ tutorial.read_time }} 分钟阅读</span>
        </div>
        <h3>{{ tutorial.title }}</h3>
        <p>{{ tutorial.summary }}</p>
        <div class="card-tags" aria-label="教程标签">
          <span v-for="tag in tutorial.tags.slice(0, 3)" :key="tag.id">{{ tag.name }}</span>
        </div>
        <div class="card-footer">
          <div class="card-stats">
            <span><Eye :size="15" />{{ formatCount(tutorial.views) }}</span>
            <span><Heart :size="15" />{{ tutorial.likes }}</span>
            <span>{{ formatDate(tutorial.published_at) }}</span>
          </div>
          <span class="round-arrow"><ArrowUpRight :size="18" /></span>
        </div>
      </div>
    </RouterLink>
  </article>
</template>
