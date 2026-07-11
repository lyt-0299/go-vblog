import { createRouter, createWebHistory } from 'vue-router'
import { getAccessToken } from '../services/http.js'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/admin/blogs' },
    { path: '/login', name: 'login', component: () => import('../views/LoginView.vue'), meta: { guestOnly: true } },
    {
      path: '/admin',
      component: () => import('../layouts/AdminLayout.vue'),
      meta: { requiresAuth: true },
      children: [
        { path: '', redirect: '/admin/blogs' },
        { path: 'blogs', name: 'blogs', component: () => import('../views/BlogListView.vue'), meta: { title: '文章管理' } },
        { path: 'blogs/new', name: 'blog-create', component: () => import('../views/BlogEditView.vue'), meta: { title: '新建文章' } },
        { path: 'blogs/:id/edit', name: 'blog-edit', component: () => import('../views/BlogEditView.vue'), meta: { title: '编辑文章' } },
        { path: 'users', name: 'users', component: () => import('../views/UserListView.vue'), meta: { title: '用户管理' } },
        { path: 'cmdb/hosts', name: 'cmdb-hosts', component: () => import('../views/cmdb/HostsView.vue'), meta: { title: 'CMDB 主机' } },
        { path: 'jobs/runs/:id', name: 'job-run-detail', component: () => import('../views/jobs/RunDetailView.vue'), meta: { title: '任务详情' } },
        { path: 'overview', name: 'overview', component: () => import('../views/OverviewDashboard.vue'), meta: { title: '运行概览' } },
        { path: 'roles', name: 'roles', component: () => import('../views/RoleListView.vue'), meta: { title: '角色管理' } },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/admin/blogs' },
  ],
})

router.beforeEach((to) => {
  const authenticated = Boolean(getAccessToken())
  if (to.matched.some((record) => record.meta.requiresAuth) && !authenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.meta.guestOnly && authenticated) return { name: 'blogs' }
})

export default router
