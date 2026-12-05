<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'

const props = withDefaults(defineProps<{ text: string; tag?: string; delay?: number }>(), {
  tag: 'span',
  delay: 0,
})
const root = ref<HTMLElement>()
const visible = ref(false)
const characters = computed(() => Array.from(props.text))
let observer: IntersectionObserver | undefined

onMounted(() => {
  observer = new IntersectionObserver(([entry]) => {
    if (!entry.isIntersecting) return
    visible.value = true
    observer?.disconnect()
  }, { threshold: 0.2 })
  if (root.value) observer.observe(root.value)
})
onUnmounted(() => observer?.disconnect())
</script>

<template>
  <component :is="tag" ref="root" class="ink-text" :class="{ 'is-visible': visible }" :aria-label="text">
    <span v-for="(character, index) in characters" :key="`${character}-${index}`" class="ink-char" aria-hidden="true" :style="{ animationDelay: `${delay + index * 32}ms` }">{{ character }}</span>
  </component>
</template>
