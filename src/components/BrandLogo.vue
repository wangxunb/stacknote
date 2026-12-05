<script setup lang="ts">
defineProps<{ inverse?: boolean }>()
</script>

<template>
  <span class="brand" :class="{ 'brand--inverse': inverse }" aria-label="栈引">
    <span class="brand-mark" aria-hidden="true"><i></i><i></i><b></b></span>
    <span class="brand-name">栈引</span>
    <span class="brand-en">STACKNOTE</span>
  </span>
</template>
