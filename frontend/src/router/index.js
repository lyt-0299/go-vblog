import { createRouter, createWebHistory } from 'vue-router'
import { getAccessToken } from '../services/http.js'
import { accessState, can, loadAccess } from '../stores/access.js'

const router = createRouter({
  // history 使用浏览器 History API；生产静态服务器必须配置 SPA fallback。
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
        {
          path: 'overview',
          name: 'overview',
          component: () => import('../views/OverviewDashboard.vue'),
          meta: { title: '运行概览', permission: 'observability:read' },
        },
        {
          path: 'cmdb/hosts',
          name: 'cmdb-hosts',
          component: () => import('../views/cmdb/HostsView.vue'),
          meta: { title: 'CMDB 主机', permission: 'cmdb:host:list' },
        },
        {
          path: 'roles',
          name: 'roles',
          component: () => import('../views/RoleListView.vue'),
          meta: { title: '角色管理', permission: 'rbac:role:list' },
        },
        {
          path: 'audit/events',
          name: 'audit-events',
          component: () => import('../views/audit/AuditEventsView.vue'),
          meta: { title: '审计中心', permission: 'audit:event:list' },
        },
        {
          path: 'jobs',
          name: 'jobs',
          component: () => import('../views/jobs/JobsView.vue'),
          meta: { title: '任务中心', permission: 'job:read' },
        },
        {
          path: 'jobs/:id',
          name: 'job-detail',
          component: () => import('../views/jobs/JobDetailView.vue'),
          meta: { title: '任务详情', permission: 'job:read' },
        },
        {
          path: 'releases',
          name: 'releases',
          component: () => import('../views/releases/ReleasesView.vue'),
          meta: { title: '发布中心', permission: 'release:read' },
        },
        {
          path: 'kubernetes/deployments',
          name: 'kubernetes-deployments',
          component: () => import('../views/kube/KubernetesDeploymentsView.vue'),
          meta: { title: 'Kubernetes Deployment', permission: 'k8s:deployment:list' },
        },
        {
          path: 'forbidden',
          name: 'forbidden',
          component: () => import('../views/AccessStatusView.vue'),
          meta: { title: '无权限' },
        },
        {
          path: 'access-error',
          name: 'access-error',
          component: () => import('../views/AccessStatusView.vue'),
          meta: { title: '权限加载失败' },
        },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/admin/blogs' },
  ],
})

router.beforeEach(async (to) => {
  const authenticated = Boolean(getAccessToken())
  const requiresAuth = to.matched.some((record) => record.meta.requiresAuth)
  if (requiresAuth && !authenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.meta.guestOnly && authenticated) return { name: 'blogs' }

  if (requiresAuth && accessState.status === 'idle') await loadAccess()

  const required = to.matched.map((record) => record.meta.permission).find(Boolean)
  if (!required) return
  if (accessState.status === 'failed') {
    return { name: 'access-error', query: { redirect: to.fullPath } }
  }
  if (!can(required)) return { name: 'forbidden' }
})

export default router
