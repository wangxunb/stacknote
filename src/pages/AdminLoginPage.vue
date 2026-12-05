<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, Eye, EyeOff, LoaderCircle, LockKeyhole, ShieldCheck } from 'lucide-vue-next'
import BrandLogo from '../components/BrandLogo.vue'
import { adminApi, ApiError } from '../lib/client'
import { setSEO } from '../lib/seo'

const router = useRouter()
const form = reactive({ username: '', password: '' })
const showPassword = ref(false)
const loading = ref(false)
const checking = ref(true)
const error = ref('')

onMounted(async () => {
  setSEO({ title: '管理员登录 · 栈引', description: '栈引管理员登录入口', robots: 'noindex,nofollow' })
  try {
    await adminApi.session()
    await router.replace('/admin')
  } catch {
    checking.value = false
  }
})

const submit = async () => {
  if (loading.value) return
  error.value = ''
  if (!form.username.trim() || !form.password) {
    error.value = '请输入管理员账号和密码'
    return
  }
  loading.value = true
  try {
    await adminApi.login(form.username.trim(), form.password)
    await router.replace('/admin')
  } catch (requestError) {
    error.value = requestError instanceof ApiError ? requestError.message : '登录失败，请稍后重试'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <div class="login-atmosphere" aria-hidden="true"></div>
    <RouterLink to="/" class="login-back"><ArrowLeft :size="16" />返回网站</RouterLink>
    <main class="login-card">
      <BrandLogo />
      <div class="login-heading">
        <span><LockKeyhole :size="15" />管理员入口</span>
        <h1>继续把经验写清楚。</h1>
        <p>只有站长可以进入内容管理。访客无需注册或登录。</p>
      </div>
      <div v-if="checking" class="login-checking"><LoaderCircle class="spin" :size="20" />正在检查登录状态</div>
      <form v-else @submit.prevent="submit">
        <label><span>管理员账号</span><input v-model="form.username" autocomplete="username" maxlength="64" autofocus placeholder="输入账号" /></label>
        <label><span>密码</span><div class="password-field"><input v-model="form.password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" maxlength="72" placeholder="输入密码" /><button type="button" :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword"><EyeOff v-if="showPassword" :size="18" /><Eye v-else :size="18" /></button></div></label>
        <div class="login-error" role="alert">{{ error }}</div>
        <button class="button button-primary login-submit" type="submit" :disabled="loading"><LoaderCircle v-if="loading" class="spin" :size="17" />{{ loading ? '正在登录' : '进入管理后台' }}</button>
      </form>
      <div class="login-security"><ShieldCheck :size="16" /><span>登录请求受 CSRF、会话过期和频率限制保护</span></div>
    </main>
  </div>
</template>
