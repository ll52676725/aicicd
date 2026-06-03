<!--
  @file 中间件管理页面 MiddlewareList.vue
  @description CI/CD 平台的中间件管理页面，支持：
               1. 检测系统已安装的中间件环境（JDK、Redis、MySQL等）
               2. 自动下载和安装指定版本的中间件
               3. 手动添加系统已存在的中间件
               4. 查看安装日志和状态
               5. 设置默认版本
-->
<template>
  <div class="page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>中间件管理</span>
          <div class="header-actions">
            <el-select v-model="selectedServerId" placeholder="请先在服务器管理中添加服务器" style="width: 280px; margin-right: 16px" @change="handleServerChange">
              <el-option
                v-for="server in serverList"
                :key="server.id"
                :label="`${server.name} (${server.host}:${server.port})`"
                :value="server.id"
              />
            </el-select>
            <el-tabs v-model="activeType" class="type-tabs" @tab-change="handleTypeChange">
              <el-tab-pane label="JDK" name="jdk" />
              <el-tab-pane label="Redis" name="redis" />
              <el-tab-pane label="MySQL" name="mysql" disabled />
              <el-tab-pane label="Nginx" name="nginx" disabled />
            </el-tabs>
          </div>
        </div>
      </template>

      <!-- 操作栏 -->
      <div class="action-bar">
        <el-button @click="openAddDialog" :disabled="!hasServerSelected">
          <el-icon><Plus /></el-icon>
          手动添加
        </el-button>
        <el-button @click="refreshList">
          <el-icon><Refresh /></el-icon>
          刷新
        </el-button>
      </div>

      <!-- 中间件列表 -->
      <el-table :data="middlewareList" style="width: 100%" v-loading="loading">
        <el-table-column prop="id" label="ID" width="60" />
        <el-table-column prop="name" label="名称" min-width="120" />
        <el-table-column prop="version" label="版本" width="120" />
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">{{ statusText(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="来源" width="100">
          <template #default="{ row }">
            <el-tag :type="sourceType(row.source_type)" size="small">{{ sourceText(row.source_type) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="install_path" label="安装路径" min-width="200" show-overflow-tooltip />
        <el-table-column label="默认版本" width="100" align="center">
          <template #default="{ row }">
            <el-icon v-if="row.is_default" color="#67c23a" size="20"><StarFilled /></el-icon>
            <span v-else style="color: #c0c4cc">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="120" show-overflow-tooltip />
        <el-table-column label="操作" width="360" fixed="right">
          <template #default="{ row }">
            <el-button type="primary" link @click="handleDetectForRow(row)" :loading="detecting">
              <el-icon><Search /></el-icon>检测环境
            </el-button>
            <el-button type="success" link @click="openInstallDialogForRow(row)" :disabled="row.status === 'installing'">
              <el-icon><Download /></el-icon>安装新版本
            </el-button>
            <el-button v-if="row.status === 'installing'" link @click="viewLogs(row)">查看进度</el-button>
            <el-button v-if="!row.is_default && row.status !== 'installing'" link type="success" @click="setDefault(row)">设为默认</el-button>
            <el-button link @click="viewLogs(row)">日志</el-button>
            <el-button type="danger" link @click="handleDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <el-empty v-if="!loading && middlewareList.length === 0" :description="hasServerSelected ? '暂无中间件，点击表格行中的「检测环境」或「安装新版本」开始使用' : '请先选择目标服务器'" />
    </el-card>

    <!-- 安装新版本对话框 -->
    <el-dialog v-model="showInstallDialog" :title="`在${currentServerName}安装${activeType.toUpperCase()}`" width="600px" destroy-on-close>
      <el-form :model="installForm" label-width="100px">
        <el-form-item label="版本选择">
          <el-select v-model="installForm.version" placeholder="请选择版本" style="width: 100%" @change="handleVersionChange">
            <el-option
              v-for="ver in availableVersions"
              :key="ver.version + (ver.distribution || '')"
              :label="ver.distribution ? `${ver.version} (${ver.distribution})` : ver.version"
              :value="ver.version"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="activeType === 'jdk' && selectedVersion" label="发行版">
          <el-input :value="selectedVersion?.distribution" disabled />
        </el-form-item>
        <el-form-item v-if="activeType === 'redis'" label="监听端口">
          <el-input-number v-model="installForm.port" :min="1" :max="65535" :step="1" style="width: 100%" />
        </el-form-item>
        <el-form-item v-if="activeType === 'redis'" label="认证密码">
          <el-input v-model="installForm.password" type="password" placeholder="留空则不设置密码" show-password />
        </el-form-item>
        <el-form-item label="安装路径">
          <el-input v-model="installForm.install_path" placeholder="留空使用默认路径" />
        </el-form-item>
        <el-form-item v-if="selectedVersion" label="下载地址">
          <el-input :value="selectedVersion.url" type="textarea" :rows="2" disabled />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showInstallDialog = false">取消</el-button>
        <el-button type="primary" :loading="installing" @click="confirmInstall">开始安装</el-button>
      </template>
    </el-dialog>

    <!-- 手动添加对话框 -->
    <el-dialog v-model="showAddDialog" :title="`在${currentServerName}手动添加中间件`" width="500px" destroy-on-close>
      <el-form :model="addForm" :rules="addRules" ref="addFormRef" label-width="100px">
        <el-form-item label="类型" prop="type">
          <el-select v-model="addForm.type" placeholder="请选择类型" @change="handleAddTypeChange" :disabled="loadingVersions">
            <el-option label="JDK" value="jdk" />
            <el-option label="Redis" value="redis" />
          </el-select>
        </el-form-item>
        <el-form-item label="版本" prop="version">
          <el-select v-model="addForm.version" placeholder="请选择版本" @change="handleAddVersionChange" filterable :loading="loadingVersions" style="width: 100%">
            <el-option
              v-for="ver in versionOptions"
              :key="ver.version + (ver.distribution || '')"
              :label="ver.name"
              :value="ver.version"
            >
              <span>{{ ver.name }}</span>
              <el-tag v-if="ver.source === 'installed'" type="success" size="small" style="margin-left: 8px">已安装</el-tag>
            </el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="名称" prop="name">
          <el-input v-model="addForm.name" placeholder="如：JDK 17" />
        </el-form-item>
        <el-form-item label="安装路径" prop="install_path">
          <el-input v-model="addForm.install_path" placeholder="如：/usr/local/jdk-17" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="addForm.remark" type="textarea" :rows="2" placeholder="选填" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showAddDialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="confirmAdd">保存</el-button>
      </template>
    </el-dialog>

    <!-- 日志查看对话框 -->
    <el-dialog v-model="showLogDialog" :title="'安装日志 - ' + logMiddlewareName" width="800px" destroy-on-close>
      <div class="log-toolbar">
        <el-button size="small" @click="refreshLogs" :loading="loadingLogs">
          <el-icon><Refresh /></el-icon>
          刷新
        </el-button>
        <el-button size="small" type="primary" link @click="toggleAutoRefresh">
          {{ autoRefresh ? '停止自动刷新' : '自动刷新' }}
        </el-button>
      </div>
      <div class="log-container" v-loading="loadingLogs">
        <div v-if="logList.length === 0" style="color: #c0c4cc; text-align: center; padding: 40px 0;">
          暂无日志记录
        </div>
        <div v-for="log in logList" :key="log.id" class="log-line" :class="'log-' + log.log_type">
          <span class="log-time">{{ formatTime(log.created_at) }}</span>
          <span class="log-type" :class="'type-' + log.log_type">{{ log.log_type }}</span>
          <span class="log-content">{{ log.content }}</span>
        </div>
        <div ref="logBottom" />
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, onUnmounted, nextTick } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { middlewareAPI, serverAPI } from '../api'

const loading = ref(false)
const detecting = ref(false)
const installing = ref(false)
const saving = ref(false)
const loadingLogs = ref(false)

const activeType = ref('jdk')
const selectedServerId = ref(null)
const middlewareList = ref([])
const serverList = ref([])

// 当前选中的服务器名称
const currentServerName = computed(() => {
  const server = serverList.value.find(s => s.id === selectedServerId.value)
  return server ? server.name : '未选择'
})

// 是否已选择服务器
const hasServerSelected = computed(() => {
  return selectedServerId.value !== null && selectedServerId.value > 0
})

// 安装对话框
const showInstallDialog = ref(false)
const availableVersions = ref([])
const selectedVersion = ref(null)
const installForm = reactive({
  version: '',
  distribution: '',
  install_path: '',
  port: 6379,
  password: ''
})

// 手动添加对话框
const showAddDialog = ref(false)
const addFormRef = ref()
const loadingVersions = ref(false)
const versionOptions = ref([])
const addForm = reactive({
  type: 'jdk',
  name: '',
  version: '',
  install_path: '',
  remark: ''
})
const addRules = {
  type: [{ required: true, message: '请选择类型', trigger: 'change' }],
  name: [{ required: true, message: '请输入名称', trigger: 'blur' }],
  version: [{ required: true, message: '请选择版本', trigger: 'change' }],
  install_path: [{ required: true, message: '请输入安装路径', trigger: 'blur' }]
}

// 日志对话框
const showLogDialog = ref(false)
const logMiddlewareName = ref('')
const logMiddlewareId = ref(null)
const logList = ref([])
const logBottom = ref(null)
const autoRefresh = ref(true)
let refreshTimer = null

// 状态标签类型映射
const statusType = (s) => ({
  not_installed: 'info',
  installing: 'warning',
  installed: 'success',
  failed: 'danger',
  referenced: ''
}[s] || 'info')

// 状态文本映射
const statusText = (s) => ({
  not_installed: '未安装',
  installing: '安装中',
  installed: '已安装',
  failed: '失败',
  referenced: '已引用'
}[s] || s)

// 来源类型映射
const sourceType = (s) => ({
  auto: 'primary',
  manual: 'success',
  system: 'info'
}[s] || 'info')

// 来源文本映射
const sourceText = (s) => ({
  auto: '自动安装',
  manual: '手动添加',
  system: '系统检测'
}[s] || s)

// 格式化时间
const formatTime = (t) => {
  if (!t) return ''
  const d = new Date(t)
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

// 切换目标服务器
const handleServerChange = () => {
  loadMiddlewareList()
}

// 切换中间件类型
const handleTypeChange = () => {
  loadMiddlewareList()
}

// 加载中间件列表（按当前选中的服务器筛选）
const loadMiddlewareList = async () => {
  loading.value = true
  try {
    if (!hasServerSelected.value) {
      middlewareList.value = []
      return
    }
    const result = await middlewareAPI.list({ type: activeType.value })
    // 按当前选中的服务器筛选
    middlewareList.value = (result.list || []).filter(item => item.server_id === selectedServerId.value)
  } catch (e) {
    console.error('加载中间件列表失败:', e)
  } finally {
    loading.value = false
  }
}

// 刷新列表
const refreshList = () => {
  loadMiddlewareList()
}

// 检测环境（基于表格行操作，检测当前选中的服务器）
const handleDetectForRow = async () => {
  if (!hasServerSelected.value) {
    ElMessage.warning('请先选择目标服务器')
    return
  }
  detecting.value = true
  try {
    let result
    const typeName = activeType.value.toUpperCase()
    if (activeType.value === 'jdk') {
      result = await middlewareAPI.detectJDK({ auto_save: true, server_id: selectedServerId.value })
    } else if (activeType.value === 'redis') {
      result = await middlewareAPI.detectRedis({ auto_save: true, server_id: selectedServerId.value })
    }
    ElMessage.success(`检测完成，共找到 ${result.count} 个${typeName}环境`)
    loadMiddlewareList()
  } catch (e) {
    ElMessage.error('环境检测失败')
  } finally {
    detecting.value = false
  }
}

// 安装新版本（基于表格行操作，安装到当前选中的服务器）
const openInstallDialogForRow = async () => {
  if (!hasServerSelected.value) {
    ElMessage.warning('请先选择目标服务器')
    return
  }
  installForm.version = ''
  installForm.distribution = ''
  installForm.install_path = ''
  installForm.port = 6379
  installForm.password = ''
  selectedVersion.value = null
  availableVersions.value = []

  try {
    let result
    if (activeType.value === 'jdk') {
      result = await middlewareAPI.getJDKVersions()
    } else if (activeType.value === 'redis') {
      result = await middlewareAPI.getRedisVersions()
    }
    availableVersions.value = result.list || []
    showInstallDialog.value = true
  } catch (e) {
    ElMessage.error('获取可用版本失败')
  }
}

// 加载服务器列表（从服务器管理获取）
const loadServerList = async () => {
  try {
    const result = await serverAPI.listByType('ssh')
    // 后端返回的是数组，不是 { list: [...] } 格式
    serverList.value = Array.isArray(result) ? result : (result.list || [])
    // 自动选中第一个服务器
    if (serverList.value.length > 0 && !selectedServerId.value) {
      selectedServerId.value = serverList.value[0].id
    }
  } catch (e) {
    console.error('加载服务器列表失败:', e)
  }
}

// 版本选择变化
const handleVersionChange = () => {
  selectedVersion.value = availableVersions.value.find(v => v.version === installForm.version)
  if (selectedVersion.value) {
    installForm.distribution = selectedVersion.value.distribution
  }
}

// 确认安装（使用顶部选中的服务器）
const confirmInstall = async () => {
  if (!installForm.version) {
    ElMessage.warning('请选择要安装的版本')
    return
  }

  installing.value = true
  try {
    let middleware
    if (activeType.value === 'jdk') {
      middleware = await middlewareAPI.installJDK({
        version: installForm.version,
        distribution: installForm.distribution,
        install_path: installForm.install_path,
        server_id: selectedServerId.value
      })
    } else if (activeType.value === 'redis') {
      middleware = await middlewareAPI.installRedis({
        version: installForm.version,
        install_path: installForm.install_path,
        server_id: selectedServerId.value,
        port: installForm.port,
        password: installForm.password
      })
    }
    ElMessage.success('安装任务已启动')
    showInstallDialog.value = false
    loadMiddlewareList()

    // 自动打开日志
    setTimeout(() => {
      viewLogs(middleware)
    }, 500)
  } catch (e) {
    ElMessage.error('启动安装失败')
  } finally {
    installing.value = false
  }
}

// 加载版本选项列表
const loadVersionOptions = async (type) => {
  loadingVersions.value = true
  try {
    const params = { type: type }
    if (selectedServerId.value !== null && selectedServerId.value !== undefined) {
      params.server_id = selectedServerId.value
    }
    const result = await middlewareAPI.getVersions(params)
    versionOptions.value = result.list || []
  } catch (e) {
    console.error('加载版本列表失败:', e)
    ElMessage.error('加载版本列表失败')
  } finally {
    loadingVersions.value = false
  }
}

// 手动添加对话框中类型变化
const handleAddTypeChange = () => {
  addForm.version = ''
  addForm.name = ''
  addForm.install_path = ''
  loadVersionOptions(addForm.type)
}

// 手动添加对话框中版本变化
const handleAddVersionChange = () => {
  const selected = versionOptions.value.find(v => v.version === addForm.version)
  if (selected) {
    addForm.name = selected.name
    addForm.install_path = selected.install_path
  }
}

// 打开手动添加对话框（使用顶部选中的服务器）
const openAddDialog = () => {
  if (!hasServerSelected.value) {
    ElMessage.warning('请先选择目标服务器')
    return
  }
  Object.assign(addForm, {
    type: activeType.value,
    name: '',
    version: '',
    install_path: '',
    remark: ''
  })
  versionOptions.value = []
  showAddDialog.value = true
  loadVersionOptions(activeType.value)
}

// 确认添加（使用顶部选中的服务器）
const confirmAdd = async () => {
  try {
    await addFormRef.value.validate()
  } catch (e) {
    return
  }

  saving.value = true
  try {
    await middlewareAPI.save({
      ...addForm,
      server_id: selectedServerId.value
    })
    ElMessage.success('添加成功')
    showAddDialog.value = false
    loadMiddlewareList()
  } catch (e) {
    ElMessage.error('添加失败')
  } finally {
    saving.value = false
  }
}

// 设置默认版本
const setDefault = async (row) => {
  try {
    await middlewareAPI.setDefault(row.id)
    ElMessage.success('已设为默认版本')
    loadMiddlewareList()
  } catch (e) {
    ElMessage.error('设置失败')
  }
}

// 删除中间件
const handleDelete = async (row) => {
  try {
    await ElMessageBox.confirm(
      `确定删除 "${row.name}"? 自动安装的中间件会同时删除文件，手动添加的仅删除记录。`,
      '提示',
      { type: 'warning' }
    )
    await middlewareAPI.remove(row.id)
    ElMessage.success('删除成功')
    loadMiddlewareList()
  } catch (e) {}
}

// 查看日志
const viewLogs = async (row) => {
  logMiddlewareName.value = row.name
  logMiddlewareId.value = row.id
  logList.value = []
  showLogDialog.value = true
  await refreshLogs()

  // 开始自动刷新
  if (autoRefresh.value) {
    startAutoRefresh()
  }
}

// 刷新日志
const refreshLogs = async () => {
  if (!logMiddlewareId.value) return
  loadingLogs.value = true
  try {
    const result = await middlewareAPI.getLogs(logMiddlewareId.value)
    logList.value = result.list || []
    // 滚动到底部
    nextTick(() => {
      logBottom.value?.scrollIntoView({ behavior: 'smooth' })
    })
  } catch (e) {
    console.error('获取日志失败:', e)
  } finally {
    loadingLogs.value = false
  }
}

// 切换自动刷新
const toggleAutoRefresh = () => {
  autoRefresh.value = !autoRefresh.value
  if (autoRefresh.value) {
    startAutoRefresh()
  } else {
    stopAutoRefresh()
  }
}

// 开始自动刷新
const startAutoRefresh = () => {
  stopAutoRefresh()
  refreshTimer = setInterval(() => {
    if (showLogDialog.value) {
      refreshLogs()
    } else {
      stopAutoRefresh()
    }
  }, 3000)
}

// 停止自动刷新
const stopAutoRefresh = () => {
  if (refreshTimer) {
    clearInterval(refreshTimer)
    refreshTimer = null
  }
}

// 组件卸载时清理
onUnmounted(() => {
  stopAutoRefresh()
})

onMounted(() => {
  loadMiddlewareList()
  loadServerList()
})
</script>

<style scoped>
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.type-tabs {
  margin-right: 12px;
}

.action-bar {
  display: flex;
  gap: 12px;
  margin-bottom: 16px;
  flex-wrap: wrap;
}

.log-toolbar {
  display: flex;
  align-items: center;
  margin-bottom: 12px;
}

.log-container {
  background: #1e1e1e;
  border-radius: 6px;
  padding: 12px;
  max-height: 500px;
  overflow-y: auto;
  font-family: 'Consolas', 'Monaco', 'Courier New', monospace;
  font-size: 13px;
  line-height: 1.6;
}

.log-line {
  display: flex;
  align-items: flex-start;
  padding: 2px 0;
  border-bottom: 1px solid rgba(255, 255, 255, 0.05);
  flex-wrap: wrap;
}

.log-time {
  color: #6a9955;
  margin-right: 8px;
  white-space: nowrap;
  font-size: 12px;
}

.log-type {
  margin-right: 8px;
  padding: 0 6px;
  border-radius: 3px;
  font-size: 11px;
  font-weight: bold;
  white-space: nowrap;
}

.type-system {
  color: #569cd6;
  background: rgba(86, 156, 214, 0.1);
}

.type-stdout {
  color: #d4d4d4;
  background: rgba(212, 212, 212, 0.1);
}

.type-stderr {
  color: #f44747;
  background: rgba(244, 71, 71, 0.1);
}

.log-content {
  color: #d4d4d4;
  word-break: break-all;
}

.log-stderr .log-content {
  color: #f44747;
}

.log-system .log-content {
  color: #569cd6;
}
</style>
