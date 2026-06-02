<!--
  @file Jar包部署管理页面 JarDeployList.vue
  @description CI/CD 平台的 Jar 包部署管理页面，支持：
               1. 上传 Jar 包（支持配置应用名称、端口、JVM参数、Profile等）
               2. 启动/停止/重启 Jar 应用
               3. 查看应用运行状态和日志
               4. 健康检查
               5. 删除部署
-->
<template>
  <div class="page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>Jar包部署</span>
          <div class="header-actions">
            <el-input v-model="appNameFilter" placeholder="搜索应用名称" style="width: 180px; margin-right: 12px" clearable @input="loadData" />
            <el-select v-model="statusFilter" placeholder="运行状态" clearable style="width: 130px; margin-right: 12px" @change="loadData">
              <el-option label="已上传" value="uploaded" />
              <el-option label="运行中" value="running" />
              <el-option label="已停止" value="stopped" />
              <el-option label="异常" value="failed" />
              <el-option label="重启中" value="restarting" />
            </el-select>
            <el-button type="primary" @click="openUploadDialog">
              <el-icon><Upload /></el-icon>
              上传Jar包
            </el-button>
          </div>
        </div>
      </template>

      <el-table :data="list" style="width: 100%" v-loading="loading">
        <el-table-column prop="id" label="ID" width="60" />
        <el-table-column prop="app_name" label="应用名称" min-width="140" />
        <el-table-column prop="file_name" label="文件名称" min-width="180" show-overflow-tooltip />
        <el-table-column label="文件大小" width="110">
          <template #default="{ row }">
            {{ formatFileSize(row.file_size) }}
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">{{ statusText(row.status) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="port" label="端口" width="80" />
        <el-table-column prop="pid" label="PID" width="80">
          <template #default="{ row }">
            <span v-if="row.pid > 0">{{ row.pid }}</span>
            <span v-else style="color: #c0c4cc">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="profile" label="Profile" width="90">
          <template #default="{ row }">
            <span v-if="row.profile">{{ row.profile }}</span>
            <span v-else style="color: #c0c4cc">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="120" show-overflow-tooltip />
        <el-table-column label="操作" width="300" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.status === 'uploaded' || row.status === 'stopped' || row.status === 'failed'" type="success" link @click="startApp(row)">启动</el-button>
            <el-button v-if="row.status === 'running'" type="warning" link @click="stopApp(row)">停止</el-button>
            <el-button v-if="row.status === 'running'" type="primary" link @click="restartApp(row)">重启</el-button>
            <el-button link @click="viewLogs(row)">日志</el-button>
            <el-button link @click="healthCheckApp(row)">健康检查</el-button>
            <el-button type="danger" link @click="deleteApp(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <el-pagination
        v-model:current-page="page"
        v-model:page-size="size"
        :total="total"
        :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next, jumper"
        @size-change="loadData"
        @current-change="loadData"
        style="margin-top: 16px; justify-content: flex-end"
      />
    </el-card>

    <!-- 上传Jar包对话框 -->
    <el-dialog v-model="showUploadDialog" title="上传Jar包" width="600px" destroy-on-close>
      <el-form :model="uploadForm" :rules="uploadRules" ref="uploadFormRef" label-width="110px">
        <el-form-item label="Jar包文件" prop="file">
          <el-upload
            ref="uploadRef"
            :auto-upload="false"
            :limit="1"
            :on-change="handleFileChange"
            :on-remove="handleFileRemove"
            accept=".jar"
            drag
          >
            <el-icon class="el-icon--upload"><UploadFilled /></el-icon>
            <div class="el-upload__text">将Jar包拖拽到此处，或<em>点击上传</em></div>
            <template #tip>
              <div class="el-upload__tip">仅支持.jar文件</div>
            </template>
          </el-upload>
        </el-form-item>
        <el-form-item label="应用名称" prop="app_name">
          <el-input v-model="uploadForm.app_name" placeholder="如：user-service、order-service" />
        </el-form-item>
        <el-form-item label="应用端口" prop="port">
          <el-input v-model.number="uploadForm.port" type="number" :min="1" :max="65535" placeholder="如：8080" />
        </el-form-item>
        <el-form-item label="JVM参数">
          <el-input v-model="uploadForm.jvm_options" placeholder="如：-Xmx512m -Xms256m" />
        </el-form-item>
        <el-form-item label="Spring Profile">
          <el-input v-model="uploadForm.profile" placeholder="如：dev、test、prod" />
        </el-form-item>
        <el-form-item label="健康检查路径">
          <el-input v-model="uploadForm.health_check" placeholder="如：/actuator/health 或 /health，留空使用默认" />
        </el-form-item>
        <el-form-item label="程序参数">
          <el-input v-model="uploadForm.program_args" placeholder="如：--server.port=8080" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="uploadForm.remark" type="textarea" :rows="2" placeholder="部署备注或说明" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showUploadDialog = false">取消</el-button>
        <el-button type="primary" :loading="uploading" @click="submitUpload">上传并部署</el-button>
      </template>
    </el-dialog>

    <!-- 启动参数对话框 -->
    <el-dialog v-model="showStartDialog" title="启动Jar应用" width="500px" destroy-on-close>
      <el-form :model="startForm" label-width="110px">
        <el-form-item label="应用名称">
          <el-input :value="startForm.app_name" disabled />
        </el-form-item>
        <el-form-item label="应用端口">
          <el-input v-model.number="startForm.port" type="number" :min="1" :max="65535" :placeholder="'默认: ' + startForm.original_port" />
        </el-form-item>
        <el-form-item label="JVM参数">
          <el-input v-model="startForm.jvm_options" :placeholder="'默认: ' + (startForm.original_jvm || '无')" />
        </el-form-item>
        <el-form-item label="Spring Profile">
          <el-input v-model="startForm.profile" :placeholder="'默认: ' + (startForm.original_profile || '无')" />
        </el-form-item>
        <el-form-item label="程序参数">
          <el-input v-model="startForm.program_args" :placeholder="'默认: ' + (startForm.original_args || '无')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showStartDialog = false">取消</el-button>
        <el-button type="primary" :loading="starting" @click="confirmStart">确认启动</el-button>
      </template>
    </el-dialog>

    <!-- 日志查看对话框 -->
    <el-dialog v-model="showLogDialog" :title="'运行日志 - ' + logAppName" width="800px" destroy-on-close>
      <div class="log-toolbar">
        <el-button size="small" @click="refreshLogs" :loading="loadingLogs">
          <el-icon><Refresh /></el-icon>
          刷新
        </el-button>
        <el-select v-model="logTail" size="small" style="width: 150px; margin-left: 8px" @change="refreshLogs">
          <el-option label="最近50行" :value="50" />
          <el-option label="最近100行" :value="100" />
          <el-option label="最近200行" :value="200" />
          <el-option label="全部日志" :value="0" />
        </el-select>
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
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { jarAPI } from '../api'

const list = ref([])
const loading = ref(false)
const total = ref(0)
const page = ref(1)
const size = ref(10)
const appNameFilter = ref('')
const statusFilter = ref('')

const showUploadDialog = ref(false)
const uploading = ref(false)
const uploadFormRef = ref()
const uploadRef = ref()
const selectedFile = ref(null)

const uploadForm = reactive({
  app_name: '',
  port: 8080,
  jvm_options: '',
  profile: '',
  health_check: '',
  program_args: '',
  remark: ''
})

const uploadRules = {
  app_name: [{ required: true, message: '请输入应用名称', trigger: 'blur' }]
}

const showStartDialog = ref(false)
const starting = ref(false)
const startDeployId = ref(null)
const startForm = reactive({
  app_name: '',
  port: null,
  jvm_options: '',
  profile: '',
  program_args: '',
  original_port: '',
  original_jvm: '',
  original_profile: '',
  original_args: ''
})

const showLogDialog = ref(false)
const logAppName = ref('')
const logDeployId = ref(null)
const logList = ref([])
const logTail = ref(50)
const loadingLogs = ref(false)

/**
 * 状态标签类型映射
 */
const statusType = (s) => ({
  uploaded: 'info',
  running: 'success',
  stopped: 'warning',
  failed: 'danger',
  restarting: ''
}[s] || 'info')

/**
 * 状态文本映射
 */
const statusText = (s) => ({
  uploaded: '已上传',
  running: '运行中',
  stopped: '已停止',
  failed: '异常',
  restarting: '重启中'
}[s] || s)

/**
 * 格式化文件大小
 */
const formatFileSize = (bytes) => {
  if (!bytes || bytes === 0) return '-'
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
  return (bytes / (1024 * 1024 * 1024)).toFixed(1) + ' GB'
}

/**
 * 格式化时间
 */
const formatTime = (t) => {
  if (!t) return ''
  const d = new Date(t)
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

/**
 * 加载部署列表
 */
const loadData = async () => {
  loading.value = true
  try {
    const params = { page: page.value, size: size.value }
    if (appNameFilter.value) params.app_name = appNameFilter.value
    if (statusFilter.value) params.status = statusFilter.value
    const result = await jarAPI.list(params)
    list.value = result.list || []
    total.value = result.total || 0
  } catch (e) {
    console.error('加载Jar部署列表失败:', e)
  } finally {
    loading.value = false
  }
}

/**
 * 打开上传对话框
 */
const openUploadDialog = () => {
  Object.assign(uploadForm, {
    app_name: '',
    port: 8080,
    jvm_options: '',
    profile: '',
    program_args: '',
    remark: ''
  })
  selectedFile.value = null
  showUploadDialog.value = true
}

/**
 * 文件选择变化
 */
const handleFileChange = (file) => {
  selectedFile.value = file
  if (!uploadForm.app_name && file.name) {
    const nameWithoutExt = file.name.replace(/\.jar$/i, '')
    uploadForm.app_name = nameWithoutExt
  }
}

/**
 * 文件移除
 */
const handleFileRemove = () => {
  selectedFile.value = null
}

/**
 * 提交上传
 */
const submitUpload = async () => {
  try {
    await uploadFormRef.value.validate()
  } catch (e) {
    return
  }

  if (!selectedFile.value) {
    ElMessage.warning('请选择要上传的Jar包文件')
    return
  }

  uploading.value = true
  try {
    const formData = new FormData()
    formData.append('file', selectedFile.value.raw)
    formData.append('app_name', uploadForm.app_name)
    if (uploadForm.port) formData.append('port', uploadForm.port)
    if (uploadForm.jvm_options) formData.append('jvm_options', uploadForm.jvm_options)
    if (uploadForm.profile) formData.append('profile', uploadForm.profile)
    if (uploadForm.program_args) formData.append('program_args', uploadForm.program_args)
    if (uploadForm.remark) formData.append('remark', uploadForm.remark)

    await jarAPI.upload(formData)
    ElMessage.success('Jar包上传成功')
    showUploadDialog.value = false
    loadData()
  } catch (e) {
    console.error('上传Jar包失败:', e)
  } finally {
    uploading.value = false
  }
}

/**
 * 启动应用
 */
const startApp = (row) => {
  startDeployId.value = row.id
  Object.assign(startForm, {
    app_name: row.app_name,
    port: null,
    jvm_options: '',
    profile: '',
    program_args: '',
    original_port: row.port || '无',
    original_jvm: row.jvm_options || '无',
    original_profile: row.profile || '无',
    original_args: row.program_args || '无'
  })
  showStartDialog.value = true
}

/**
 * 确认启动
 */
const confirmStart = async () => {
  starting.value = true
  try {
    const data = {}
    if (startForm.port) data.port = startForm.port
    if (startForm.jvm_options) data.jvm_options = startForm.jvm_options
    if (startForm.profile) data.profile = startForm.profile
    if (startForm.program_args) data.program_args = startForm.program_args

    await jarAPI.start(startDeployId.value, data)
    ElMessage.success('Jar应用启动中...')
    showStartDialog.value = false
    setTimeout(loadData, 2000)
  } catch (e) {
    console.error('启动Jar应用失败:', e)
  } finally {
    starting.value = false
  }
}

/**
 * 停止应用
 */
const stopApp = async (row) => {
  try {
    await ElMessageBox.confirm(`确定停止应用 "${row.app_name}"?`, '提示', { type: 'warning' })
    await jarAPI.stop(row.id)
    ElMessage.success('应用停止中...')
    setTimeout(loadData, 1500)
  } catch (e) {}
}

/**
 * 重启应用
 */
const restartApp = async (row) => {
  try {
    await ElMessageBox.confirm(`确定重启应用 "${row.app_name}"?`, '提示', { type: 'warning' })
    await jarAPI.restart(row.id)
    ElMessage.success('应用重启中...')
    setTimeout(loadData, 2000)
  } catch (e) {}
}

/**
 * 健康检查
 */
const healthCheckApp = async (row) => {
  try {
    const result = await jarAPI.healthCheck(row.id)
    if (result.healthy) {
      ElMessage.success(`应用 "${row.app_name}" 运行正常: ${result.message}`)
    } else {
      ElMessage.warning(`应用 "${row.app_name}" 健康检查异常: ${result.message}`)
    }
  } catch (e) {
    ElMessage.error('健康检查失败')
  }
}

/**
 * 查看日志
 */
const viewLogs = async (row) => {
  logAppName.value = row.app_name
  logDeployId.value = row.id
  logList.value = []
  showLogDialog.value = true
  await refreshLogs()
}

/**
 * 刷新日志
 */
const refreshLogs = async () => {
  if (!logDeployId.value) return
  loadingLogs.value = true
  try {
    const params = {}
    if (logTail.value > 0) params.tail = logTail.value
    const result = await jarAPI.getLogs(logDeployId.value, params)
    logList.value = Array.isArray(result) ? result : []
  } catch (e) {
    console.error('获取日志失败:', e)
  } finally {
    loadingLogs.value = false
  }
}

/**
 * 删除部署
 */
const deleteApp = async (row) => {
  try {
    await ElMessageBox.confirm(
      `确定删除应用 "${row.app_name}"? 该操作将同时删除相关文件，不可恢复！`,
      '警告',
      { type: 'error', confirmButtonText: '确定删除', cancelButtonText: '取消' }
    )
    await jarAPI.remove(row.id)
    ElMessage.success('删除成功')
    loadData()
  } catch (e) {}
}

onMounted(loadData)
</script>

<style scoped>
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.header-actions {
  display: flex;
  align-items: center;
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
}

.log-line:hover {
  background: rgba(255, 255, 255, 0.05);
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

.type-stdout {
  color: #d4d4d4;
  background: rgba(212, 212, 212, 0.1);
}

.type-stderr {
  color: #f44747;
  background: rgba(244, 71, 71, 0.1);
}

.type-system {
  color: #569cd6;
  background: rgba(86, 156, 214, 0.1);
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
