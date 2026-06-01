<!--
  @file 构建详情页面 BuildDetail.vue
  @description 展示单次构建的详细信息，包括构建状态、分支、提交哈希、触发方式等元数据，
               实时构建日志（WebSocket 推送），以及取消构建和触发部署功能。
               构建运行时自动建立 WebSocket 连接接收实时日志，并定时轮询构建状态。
-->
<template>
  <div class="page">
    <!-- 构建信息卡片 -->
    <el-card v-if="build">
      <template #header>
        <div class="card-header">
          <div class="build-header">
            <div class="build-title">
              <!-- 构建状态标签 -->
              <el-tag size="large" :type="statusType(build.status)">
                {{ statusText(build.status) }}
              </el-tag>
              <h3 style="margin: 0">#{{ build.build_number }}</h3>
            </div>
            <!-- 构建元数据：分支、提交、触发方式、耗时 -->
            <div class="build-meta">
              <span>分支: <el-tag type="info">{{ build.branch }}</el-tag></span>
              <span v-if="build.commit">提交: {{ build.commit.slice(0, 12) }}</span>
              <span>触发: {{ triggerText(build.trigger_type) }}</span>
              <span>耗时: {{ build.duration || '-' }} 秒</span>
            </div>
          </div>
          <div>
            <!-- 运行中时可取消构建 -->
            <el-button v-if="build.status === 'running'" type="warning" @click="cancelBuild">
              <el-icon><Close /></el-icon>
              取消构建
            </el-button>
            <!-- 成功时可触发部署 -->
            <el-button v-if="build.status === 'success'" type="success" @click="showDeployDialog = true">
              <el-icon><Upload /></el-icon>
              部署
            </el-button>
            <el-button @click="$router.back()">返回</el-button>
          </div>
        </div>
      </template>
    </el-card>

    <!-- 构建日志卡片 -->
    <el-card style="margin-top: 20px">
      <template #header>
        <div class="card-header">
          <span>构建日志</span>
          <div>
            <!-- 实时连接状态标识 -->
            <el-tag v-if="connected" type="success" size="small">实时</el-tag>
            <el-tag v-else type="info" size="small">历史</el-tag>
          </div>
        </div>
      </template>

      <!-- 日志内容容器 -->
      <div class="log-container" ref="logContainer">
        <div v-for="(log, idx) in logs" :key="idx" class="log-line">
          <span class="log-stage">[{{ log.stage }}]</span>
          <span class="log-content">{{ log.content }}</span>
        </div>
        <div v-if="loading" class="log-loading">
          <el-icon class="is-loading"><Loading /></el-icon>
          <span>加载中...</span>
        </div>
      </div>
    </el-card>

    <!-- 部署配置对话框 -->
    <el-dialog v-model="showDeployDialog" title="部署配置" width="600px" destroy-on-close>
      <el-form :model="deployForm" :rules="deployRules" ref="deployFormRef" label-width="100px">
        <el-form-item label="部署策略" prop="strategy">
          <el-select v-model="deployForm.strategy" style="width: 100%">
            <el-option label="SSH集群" value="ssh" />
            <el-option label="Docker" value="docker" />
            <el-option label="Kubernetes" value="k8s" />
          </el-select>
        </el-form-item>
        <el-form-item label="部署配置">
          <el-input
            v-model="deployForm.config"
            type="textarea"
            :rows="8"
            placeholder="YAML格式部署配置 (可选)"
            style="font-family: monospace"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showDeployDialog = false">取消</el-button>
        <el-button type="primary" :loading="deploying" @click="confirmDeploy">开始部署</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { buildAPI, deployAPI } from '../api'

const route = useRoute()
const router = useRouter()
/** @type {number} 从路由参数获取的构建 ID */
const buildId = Number(route.params.id)

/** @type {import('vue').Ref<Object|null>} 构建详情数据 */
const build = ref(null)
/** @type {import('vue').Ref<Array>} 构建日志列表 */
const logs = ref([])
/** @type {import('vue').Ref<boolean>} 日志加载状态 */
const loading = ref(true)
/** @type {import('vue').Ref<boolean>} WebSocket 连接状态 */
const connected = ref(false)
/** @type {import('vue').Ref<boolean>} 部署对话框显示状态 */
const showDeployDialog = ref(false)
/** @type {import('vue').Ref<boolean>} 部署按钮加载状态 */
const deploying = ref(false)
/** @type {import('vue').Ref} 部署表单组件引用 */
const deployFormRef = ref()
/** @type {import('vue').Ref<HTMLElement|null>} 日志容器 DOM 引用，用于自动滚动 */
const logContainer = ref(null)
/** @type {WebSocket|null} WebSocket 连接实例 */
let ws = null

/** 部署表单数据 */
const deployForm = ref({
  strategy: 'ssh',
  config: ''
})

/** 部署表单验证规则 */
const deployRules = {
  strategy: [{ required: true, message: '请选择部署策略', trigger: 'change' }]
}

/** 构建状态到标签类型的映射 */
const statusType = (s) => ({ success: 'success', failed: 'danger', running: 'primary', pending: 'info', cancelled: 'warning' }[s] || 'info')
/** 构建状态到中文文本的映射 */
const statusText = (s) => ({ success: '构建成功', failed: '构建失败', running: '构建中', pending: '等待中', cancelled: '已取消' }[s] || s)
/** 触发方式到中文文本的映射 */
const triggerText = (t) => ({ manual: '手动触发', push: '代码推送', schedule: '定时任务', webhook: 'Webhook' }[t] || t)

/**
 * 加载构建详情和日志
 * @description 请求构建详情接口和日志接口，日志加载完成后自动滚动到底部
 */
const loadBuild = async () => {
  build.value = await buildAPI.get(buildId)
  const logData = await buildAPI.getLogs(buildId)
  logs.value = logData || []
  loading.value = false
  await scrollToBottom()
}

/**
 * 建立 WebSocket 连接以接收实时构建日志
 * @description 根据当前页面协议自动选择 ws/wss，
 *              连接成功后标记为实时状态，收到消息后追加到日志列表并滚动到底部
 */
const connectWS = () => {
  const token = localStorage.getItem('token')
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const wsUrl = `${protocol}//${window.location.host}/api/v1/ws/builds/${buildId}/logs?token=${token}`
  ws = new WebSocket(wsUrl)

  ws.onopen = () => {
    connected.value = true
  }

  ws.onmessage = (event) => {
    try {
      const data = JSON.parse(event.data)
      logs.value.push(data)
      scrollToBottom()
    } catch (e) {}
  }

  ws.onclose = () => {
    connected.value = false
  }
}

/**
 * 滚动日志容器到底部
 * @description 在 DOM 更新后将日志容器滚动到最底部，确保用户看到最新日志
 */
const scrollToBottom = async () => {
  await nextTick()
  if (logContainer.value) {
    logContainer.value.scrollTop = logContainer.value.scrollHeight
  }
}

/**
 * 取消构建
 * @description 确认后调用取消构建接口并刷新构建详情
 */
const cancelBuild = async () => {
  try {
    await ElMessageBox.confirm('确定取消该构建?', '提示', { type: 'warning' })
    await buildAPI.cancel(buildId)
    ElMessage.success('已取消')
    loadBuild()
  } catch (e) {}
}

/**
 * 确认部署
 * @description 验证部署表单后，调用部署触发接口并跳转到部署列表页
 */
const confirmDeploy = async () => {
  try {
    await deployFormRef.value.validate()
    deploying.value = true
    await deployAPI.trigger({
      build_id: buildId,
      project_id: build.value.project_id,
      strategy: deployForm.value.strategy,
      config: deployForm.value.config
    })
    ElMessage.success('部署已触发')
    showDeployDialog.value = false
    router.push('/deploys')
  } catch (e) {} finally {
    deploying.value = false
  }
}

/** 定时轮询构建状态的定时器 ID */
let refreshTimer = null

onMounted(async () => {
  await loadBuild()
  // 构建运行中时：建立 WebSocket 接收实时日志，并定时轮询构建状态
  if (build.value?.status === 'running') {
    connectWS()
    refreshTimer = setInterval(async () => {
      const latest = await buildAPI.get(buildId)
      // 构建完成后停止轮询和 WebSocket 连接
      if (latest.status !== 'running') {
        clearInterval(refreshTimer)
        if (ws) ws.close()
      }
    }, 5000)
  }
})

onUnmounted(() => {
  // 组件卸载时清理 WebSocket 连接和定时器
  if (ws) ws.close()
  if (refreshTimer) clearInterval(refreshTimer)
})
</script>

<style scoped>
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.build-header {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.build-title {
  display: flex;
  align-items: center;
  gap: 12px;
}
.build-meta {
  display: flex;
  gap: 16px;
  color: #666;
  font-size: 14px;
}
/* 日志容器样式：深色背景 + 等宽字体 + 固定高度滚动 */
.log-container {
  height: 500px;
  overflow-y: auto;
  background: #1e1e1e;
  color: #d4d4d4;
  padding: 16px;
  border-radius: 6px;
  font-family: 'Fira Code', monospace;
  font-size: 13px;
  line-height: 1.6;
}
.log-line {
  margin-bottom: 4px;
  word-break: break-all;
}
/* 日志阶段名称高亮样式 */
.log-stage {
  color: #569cd6;
  margin-right: 8px;
  font-weight: bold;
}
.log-loading {
  color: #999;
  text-align: center;
  padding: 20px;
}
</style>
