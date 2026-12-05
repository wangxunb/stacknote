<script setup lang="ts">
import { ArrowUp } from 'lucide-vue-next'
import BrandLogo from './BrandLogo.vue'

const toTop = () => window.scrollTo({ top: 0, behavior: 'smooth' })
</script>

<template>
  <footer class="site-footer" id="about">
    <div class="footer-main page-shell">
      <div>
        <BrandLogo inverse />
        <p>不堆术语，不跳步骤。<br />把网站与源码搭建，写成能照着做的教程。</p>
      </div>
      <div class="footer-note">
        <span>内容导航</span>
        <RouterLink to="/">全部教程</RouterLink>
        <RouterLink to="/?category=源码部署">源码部署</RouterLink>
        <RouterLink to="/?category=网站使用">网站使用</RouterLink>
      </div>
      <button class="back-top" type="button" aria-label="返回顶部" @click="toTop"><ArrowUp :size="20" /></button>
    </div>
    <div class="footer-bottom page-shell">
      <span>© 2026 栈引 · 为实践者而写</span>
      <span>DESIGNED FOR CLEAR STEPS</span>
    </div>
  </footer>
</template>
