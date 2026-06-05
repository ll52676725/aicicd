/**
 * @file 路由配置
 * @description CI/CD 平台的前端路由配置，定义所有页面路由及导航守卫。
 *              路由采用嵌套结构，主布局下包含仪表盘、项目、流水线、构建、部署等子页面。
 *              导航守卫实现基于 Token 的登录状态检查。
 */
import { createRouter, createWebHistory } from 'vue-router'

/**
 * 路由表定义
 * @description 包含登录页和主布局（含子路由）两大顶级路由
 */
const routes = [
  {
    // 登录页（公开页面，已登录用户访问时重定向到首页）
    path: '/login',
    name: 'Login',
    component: () => import('../views/Login.vue'),
    meta: { public: true }
  },
  {
    // 主布局路由，所有业务页面均作为其子路由
    path: '/',
    component: () => import('../layouts/MainLayout.vue'),
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'Dashboard',
        component: () => import('../views/Dashboard.vue'),
        meta: { title: '仪表盘' }
      },
      {
        path: 'projects',
        name: 'ProjectList',
        component: () => import('../views/ProjectList.vue'),
        meta: { title: '项目管理' }
      },
      {
        path: 'projects/:id',
        name: 'ProjectDetail',
        component: () => import('../views/ProjectDetail.vue'),
        meta: { title: '项目详情' }
      },
      {
        path: 'pipelines',
        name: 'PipelineList',
        component: () => import('../views/PipelineList.vue'),
        meta: { title: '流水线' }
      },
      {
        path: 'pipelines/:id',
        name: 'PipelineDetail',
        component: () => import('../views/PipelineDetail.vue'),
        meta: { title: '流水线详情' }
      },
      {
        path: 'builds',
        name: 'BuildList',
        component: () => import('../views/BuildList.vue'),
        meta: { title: '构建记录' }
      },
      {
        path: 'builds/:id',
        name: 'BuildDetail',
        component: () => import('../views/BuildDetail.vue'),
        meta: { title: '构建详情' }
      },
      {
        path: 'deploys',
        name: 'DeployList',
        component: () => import('../views/DeployList.vue'),
        meta: { title: '部署记录' }
      },
      {
        path: 'jars',
        name: 'JarDeployList',
        component: () => import('../views/JarDeployList.vue'),
        meta: { title: 'Jar包部署' }
      },
      {
        path: 'servers',
        name: 'ServerList',
        component: () => import('../views/ServerList.vue'),
        meta: { title: '服务器管理' }
      },
      {
        path: 'middlewares',
        name: 'MiddlewareList',
        component: () => import('../views/MiddlewareList.vue'),
        meta: { title: '中间件管理' }
      },
      {
        path: 'adventure',
        name: 'Adventure',
        component: () => import('../views/game/Adventure.vue'),
        meta: { title: '个人冒险' }
      },
      {
        path: 'quests',
        name: 'QuestHall',
        component: () => import('../views/game/QuestHall.vue'),
        meta: { title: '任务大厅' }
      },
      {
        path: 'boss',
        name: 'BossBattle',
        component: () => import('../views/game/BossBattle.vue'),
        meta: { title: 'Boss战场' }
      },
      {
        path: 'inventory',
        name: 'Inventory',
        component: () => import('../views/game/Inventory.vue'),
        meta: { title: '装备背包' }
      }
    ]
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

/**
 * 全局前置守卫
 * @description 根据路由的 meta.public 标识和 localStorage 中的 Token 判断登录状态：
 *   - 公开页面：已登录用户重定向到首页，未登录用户正常放行
 *   - 受保护页面：已登录用户正常放行，未登录用户重定向到登录页
 * @param {Object} to - 即将进入的路由对象
 * @param {Object} from - 当前导航正要离开的路由对象
 * @param {Function} next - 放行函数
 */
router.beforeEach((to, from, next) => {
  const token = localStorage.getItem('token')
  if (to.meta.public) {
    if (token) {
      next('/')
    } else {
      next()
    }
  } else {
    if (token) {
      next()
    } else {
      next('/login')
    }
  }
})

export default router
