<script setup lang="ts">
import { computed } from 'vue'
import type { TutorialSummary } from '../lib/api'
import { categoryMark, categoryTone } from '../lib/format'

const props = defineProps<{ tutorial: TutorialSummary; compact?: boolean }>()
const tone = computed(() => categoryTone(props.tutorial.category.id))
const mark = computed(() => categoryMark(props.tutorial.category.name))
</script>

<template>
  <div class="tutorial-cover" :class="[`tone-${tone}`, { compact, 'has-photo': tutorial.cover_url }]" aria-hidden="true">
    <img v-if="tutorial.cover_url" class="cover-photo" :src="tutorial.cover_url" alt="" loading="lazy" decoding="async" />
    <div class="cover-topline">
      <span>STACKNOTE / {{ String(tutorial.id).padStart(2, '0') }}</span>
      <span>{{ tutorial.category.name }}</span>
    </div>
    <template v-if="!tutorial.cover_url">
      <div class="cover-glyph">{{ mark }}</div>
      <div class="cover-wire wire-one"></div>
      <div class="cover-wire wire-two"></div>
      <div class="cover-terminal">
        <span></span><span></span><span></span>
        <code>$ stacknote read --guide {{ String(tutorial.id).padStart(2, '0') }}</code>
      </div>
    </template>
    <div v-else class="cover-photo-label"><span>{{ mark }}</span><small>READING NOTE</small></div>
  </div>
</template>
