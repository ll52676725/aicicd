/**
 * @file API 请求模块
 * @description 基于 axios 封装的 HTTP 请求模块，包含请求/响应拦截器，
 *              以及认证、项目、流水线、构建、部署、仪表盘等模块的 API 接口定义。
 *              所有接口以 /api/v1 为基础路径，统一处理 Token 注入和错误提示。
 */
import axios from 'axios'
import { ElMessage } from 'element-plus'
import router from '../router'

/**
 * axios 实例
 * @description 创建带默认配置的 axios 实例，设置基础路径和超时时间
 */
const request = axios.create({
  baseURL: '/api/v1',
  timeout: 120000
})

/**
 * 请求拦截器
 * @description 在每个请求发送前，从 localStorage 读取 Token 并注入到 Authorization 请求头中
 */
request.interceptors.request.use(
  (config) => {
    const token = localStorage.getItem('token')
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  },
  (error) => Promise.reject(error)
)

/**
 * 响应拦截器
 * @description 统一处理后端响应格式：
 *   - code === 0 时返回 data 字段（业务成功）
 *   - 其他情况弹出错误提示并拒绝 Promise
 *   - 401 状态码自动清除凭证并跳转登录页
 */
request.interceptors.response.use(
  (response) => {
    const data = response.data
    if (data.code === 0) {
      return data.data
    }
    ElMessage.error(data.message || '请求失败')
    return Promise.reject(new Error(data.message || '请求失败'))
  },
  (error) => {
    // 401 未授权：清除本地凭证并跳转至登录页
    if (error.response?.status === 401) {
      localStorage.removeItem('token')
      localStorage.removeItem('user')
      router.push('/login')
    } else {
      ElMessage.error(error.message || '网络错误')
    }
    return Promise.reject(error)
  }
)

export default request

/**
 * 认证相关 API
 * @property {Function} login - 用户登录
 * @property {Function} register - 用户注册
 * @property {Function} profile - 获取当前用户信息
 * @property {Function} changePassword - 修改密码
 */
export const authAPI = {
  login: (data) => request.post('/auth/login', data),
  register: (data) => request.post('/auth/register', data),
  profile: () => request.get('/users/profile'),
  changePassword: (data) => request.put('/users/password', data)
}

/**
 * 项目管理 API
 * @property {Function} list - 获取项目列表（支持分页和筛选参数）
 * @property {Function} get - 获取单个项目详情
 * @property {Function} create - 创建项目
 * @property {Function} update - 更新项目
 * @property {Function} remove - 删除项目
 */
export const projectAPI = {
  list: (params) => request.get('/projects', { params }),
  get: (id) => request.get(`/projects/${id}`),
  create: (data) => request.post('/projects', data),
  update: (id, data) => request.put(`/projects/${id}`, data),
  remove: (id) => request.delete(`/projects/${id}`)
}

/**
 * 流水线管理 API
 * @property {Function} list - 获取流水线列表
 * @property {Function} get - 获取流水线详情
 * @property {Function} create - 创建流水线
 * @property {Function} update - 更新流水线
 * @property {Function} remove - 删除流水线
 */
export const pipelineAPI = {
  list: (params) => request.get('/pipelines', { params }),
  get: (id) => request.get(`/pipelines/${id}`),
  create: (data) => request.post('/pipelines', data),
  update: (id, data) => request.put(`/pipelines/${id}`, data),
  remove: (id) => request.delete(`/pipelines/${id}`)
}

/**
 * 构建管理 API
 * @property {Function} list - 获取构建列表
 * @property {Function} get - 获取构建详情
 * @property {Function} trigger - 触发构建
 * @property {Function} cancel - 取消构建
 * @property {Function} getLogs - 获取构建日志
 */
export const buildAPI = {
  list: (params) => request.get('/builds', { params }),
  get: (id) => request.get(`/builds/${id}`),
  trigger: (data) => request.post('/builds', data),
  cancel: (id) => request.post(`/builds/${id}/cancel`),
  getLogs: (id) => request.get(`/builds/${id}/logs`)
}

/**
 * 部署管理 API
 * @property {Function} list - 获取部署列表
 * @property {Function} get - 获取部署详情
 * @property {Function} trigger - 触发部署
 * @property {Function} rollback - 回滚部署
 */
export const deployAPI = {
  list: (params) => request.get('/deploys', { params }),
  get: (id) => request.get(`/deploys/${id}`),
  trigger: (data) => request.post('/deploys', data),
  rollback: (id) => request.post(`/deploys/${id}/rollback`)
}

/**
 * 部署助手 API（智能配置生成、模板管理等）
 * @property {Function} getTemplates - 获取部署模板列表
 * @property {Function} getTemplate - 获取单个模板详情
 * @property {Function} getRecommendedTemplate - 获取推荐模板
 * @property {Function} generateConfig - 生成部署配置
 * @property {Function} explainConfig - 解释配置
 * @property {Function} troubleshoot - 智能排障
 * @property {Function} getAIStatus - 获取AI助手状态
 */
export const deployHelperAPI = {
  getTemplates: (params) => request.get('/deploy-helper/templates', { params }),
  getTemplate: (id) => request.get(`/deploy-helper/templates/${id}`),
  getRecommendedTemplate: (params) => request.get('/deploy-helper/templates/recommended', { params }),
  generateConfig: (data) => request.post('/deploy-helper/generate-config', data),
  explainConfig: (data) => request.post('/deploy-helper/explain-config', data),
  troubleshoot: (data) => request.post('/deploy-helper/troubleshoot', data),
  getAIStatus: () => request.get('/deploy-helper/ai-status'),
  analyzeRepo: (data) => request.post('/deploy-helper/analyze-repo', data, { timeout: 180000 }),
  generateDeployPlan: (data) => request.post('/deploy-helper/generate-deploy-plan', data, { timeout: 180000 }),
  applyDeployPlan: (data) => request.post('/deploy-helper/apply-deploy-plan', data),
  analyzeBuildError: (data) => request.post('/deploy-helper/analyze-build-error', data, { timeout: 180000 }),
  getDockerEnv: () => request.get('/deploy-helper/docker-env'),
  pullDockerImage: (data) => request.post('/deploy-helper/docker-pull', data, { timeout: 300000 }),
  getDockerRecommendations: (params) => request.get('/deploy-helper/docker-recommendations', { params })
}

/**
 * 服务器管理 API
 * @property {Function} list - 获取服务器列表
 * @property {Function} get - 获取服务器详情
 * @property {Function} create - 创建服务器
 * @property {Function} update - 更新服务器
 * @property {Function} remove - 删除服务器
 * @property {Function} test - 测试服务器连通性
 * @property {Function} listByType - 按类型获取服务器列表（下拉选择用）
 */
export const serverAPI = {
  list: (params) => request.get('/servers', { params }),
  get: (id) => request.get(`/servers/${id}`),
  create: (data) => request.post('/servers', data),
  update: (id, data) => request.put(`/servers/${id}`, data),
  remove: (id) => request.delete(`/servers/${id}`),
  test: (id) => request.post(`/servers/${id}/test`),
  listByType: (type) => request.get(`/servers/by-type/${type}`)
}

/**
 * Jar包部署管理 API
 * @property {Function} upload - 上传Jar包（multipart/form-data）
 * @property {Function} list - 获取部署列表（支持分页和筛选）
 * @property {Function} get - 获取单个部署详情
 * @property {Function} start - 启动Jar应用
 * @property {Function} stop - 停止Jar应用
 * @property {Function} restart - 重启Jar应用
 * @property {Function} healthCheck - 健康检查
 * @property {Function} getLogs - 获取运行日志
 * @property {Function} remove - 删除部署
 */
export const jarAPI = {
  upload: (formData) => request.post('/jars/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 300000
  }),
  list: (params) => request.get('/jars', { params }),
  get: (id) => request.get(`/jars/${id}`),
  start: (id, data) => request.post(`/jars/${id}/start`, data || {}),
  stop: (id) => request.post(`/jars/${id}/stop`),
  restart: (id) => request.post(`/jars/${id}/restart`),
  healthCheck: (id) => request.post(`/jars/${id}/health-check`),
  getLogs: (id, params) => request.get(`/jars/${id}/logs`, { params }),
  remove: (id) => request.delete(`/jars/${id}`)
}

/**
 * 仪表盘 API
 * @property {Function} stats - 获取仪表盘统计数据（项目数、构建数、成功率等）
 */
export const dashboardAPI = {
  stats: () => request.get('/dashboard/stats')
}

/**
 * 中间件管理 API
 * @property {Function} list - 获取中间件列表
 * @property {Function} get - 获取单个中间件详情
 * @property {Function} save - 保存中间件（手动添加）
 * @property {Function} remove - 删除中间件
 * @property {Function} setDefault - 设置默认版本
 * @property {Function} getLogs - 获取安装日志
 * @property {Function} detectJDK - 检测系统JDK环境
 * @property {Function} getJDKVersions - 获取可安装的JDK版本
 * @property {Function} installJDK - 安装JDK
 * @property {Function} detectRedis - 检测系统Redis环境
 * @property {Function} getRedisVersions - 获取可安装的Redis版本
 * @property {Function} installRedis - 安装Redis
 */
export const middlewareAPI = {
  list: (params) => request.get('/middlewares', { params }),
  get: (id) => request.get(`/middlewares/${id}`),
  save: (data) => request.post('/middlewares', data),
  remove: (id) => request.delete(`/middlewares/${id}`),
  setDefault: (id) => request.post(`/middlewares/${id}/default`),
  getLogs: (id) => request.get(`/middlewares/${id}/logs`),
  getVersions: (params) => request.get('/middlewares/versions', { params }),
  detectJDK: (data) => request.post('/middlewares/jdk/detect', data || {}),
  getJDKVersions: () => request.get('/middlewares/jdk/versions'),
  installJDK: (data) => request.post('/middlewares/jdk/install', data),
  detectRedis: (data) => request.post('/middlewares/redis/detect', data || {}),
  getRedisVersions: () => request.get('/middlewares/redis/versions'),
  installRedis: (data) => request.post('/middlewares/redis/install', data)
}

export const gameAPI = {
  getPlayer: () => request.get('/game/player'),
  getPlayerStats: () => request.get('/game/player/stats'),
  getAchievements: () => request.get('/game/achievements'),
  getPlayerAchievements: () => request.get('/game/player/achievements'),
  getQuests: () => request.get('/game/quests'),
  getPlayerQuests: () => request.get('/game/player/quests'),
  claimQuestReward: (id) => request.post(`/game/quests/${id}/claim`),
  refreshDailyQuests: () => request.post('/game/quests/refresh'),
  getItems: () => request.get('/game/items'),
  getInventory: () => request.get('/game/player/inventory'),
  buyItem: (itemId) => request.post('/game/items/buy', { item_id: itemId }),
  useItem: (itemId) => request.post(`/game/items/${itemId}/use`),
  getBosses: () => request.get('/game/bosses'),
  startBossBattle: (bossId) => request.post('/game/bosses/battle', { boss_id: bossId }),
  attackBoss: (battleId, damage) => request.post(`/game/bosses/battle/${battleId}/attack`, { damage }),
  claimBossReward: (battleId) => request.post(`/game/bosses/battle/${battleId}/claim`),
  getPlayerBattles: () => request.get('/game/player/battles'),
  getSkills: () => request.get('/game/skills'),
  getPlayerSkills: () => request.get('/game/player/skills'),
  getGameLogs: () => request.get('/game/logs'),
  getLeaderboard: (limit) => request.get('/game/leaderboard', { params: { limit } })
}
