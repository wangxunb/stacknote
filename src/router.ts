import { createRouter, createWebHistory } from 'vue-router'
import { adminApi } from './lib/client'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: () => import('./pages/HomePage.vue') },
    { path: '/tutorial/:id', name: 'tutorial', component: () => import('./pages/TutorialPage.vue') },
    { path: '/admin/login', name: 'admin-login', component: () => import('./pages/AdminLoginPage.vue') },
    { path: '/admin', name: 'admin', component: () => import('./pages/AdminPage.vue'), meta: { requiresAdmin: true } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
    if (to.path === from.path) return false
    return { top: 0 }
  },
})

router.beforeEach(async (to) => {
  if (to.meta.requiresAdmin) {
    try {
      await adminApi.session()
      return true
    } catch {
      return { name: 'admin-login', query: { next: to.fullPath } }
    }
  }
  if (to.name === 'admin-login') {
    try {
      await adminApi.session()
      return { name: 'admin' }
    } catch {
      return true
    }
  }
  return true
})

export default router
