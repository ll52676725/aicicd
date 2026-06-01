<!--
  @file 部署列表页面 DeployList.vue
  @description CI/CD 平台的部署记录管理页面，展示所有部署记录，
               支持按状态、部署策略和项目筛选，触发新部署，查看部署详情，以及回滚操作。
-->
<template>
  <div class="deploy-list">
    <el-card shadow="never">
      <!-- 工具栏：筛选条件 + 触发部署按钮 -->
      <div class="toolbar">
        <div class="toolbar-left">
          <!-- 部署状态筛选 -->
          <el-select
            v-model="statusFilter"
            placeholder="状态筛选"
            clearable
            style="width: 140px"
            @change="fetchList"
          >
            <el-option label="等待中" value="pending" />
            <el-option label="部署中" value="running" />
            <el-option label="成功" value="success" />
            <el-option label="失败" value="failed" />
            <el-option label="已回滚" value="rollback" />
          </el-select>
          <!-- 部署策略筛选 -->
          <el-select
            v-model="strategyFilter"
            placeholder="部署策略"
            clearable
            style="width: 160px"
            @change="fetchList"
          >
            <el-option label="滚动部署" value="rolling" />
            <el-option label="蓝绿部署" value="blue_green" />
            <el-option label="金丝雀部署" value="canary" />
            <el-option label="全量部署" value="full" />
          </el-select>
          <!-- 项目筛选 -->
          <el-select
            v-model="projectIdFilter"
            placeholder="按项目筛选"
            clearable
            style="width: 200px"
            @change="fetchList"
          >
            <el-option
              v-for="p in projects"
              :key="p.id"
              :label="p.name"
              :value="p.id"
            />
          </el-select>
        </div>
        <!-- 部署按钮组 -->
        <div class="toolbar-right">
          <el-button type="success" :icon="MagicStick" @click="showEasyDeployWizard">
            🚀 一键部署
          </el-button>
          <el-button type="primary" :icon="Upload" @click="showTriggerDialog">
            高级部署
          </el-button>
        </div>
      </div>

      <!-- 部署记录表格 -->
      <el-table :data="list" stripe style="width: 100%">
        <el-table-column prop="id" label="ID" width="80" />
        <el-table-column prop="project_id" label="项目ID" width="100" />
        <el-table-column prop="build_id" label="构建ID" width="100" />
        <!-- 部署策略列 -->
        <el-table-column prop="strategy" label="部署策略" width="130">
          <template #default="{ row }">
            <el-tag size="small">{{ strategyText(row.strategy) }}</el-tag>
          </template>
        </el-table-column>
        <!-- 状态列：不同状态对应不同颜色标签 -->
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="deployStatusType(row.status)" size="small">
              {{ deployStatusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <!-- 耗时列：格式化为分秒 -->
        <el-table-column prop="duration" label="耗时" width="120">
          <template #default="{ row }">
            {{ formatDuration(row.duration) }}
          </template>
        </el-table-column>
        <el-table-column prop="started_at" label="开始时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.started_at) }}
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" min-width="180">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <!-- 操作列：查看详情、回滚（成功的部署） -->
        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button text type="primary" size="small" @click="showDetailDialog(row)">
              详情
            </el-button>
            <el-button
              v-if="row.status === 'success'"
              text type="warning" size="small"
              @click="handleRollback(row.id)"
            >
              回滚
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页组件 -->
      <div class="pagination">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="size"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next"
          @size-change="fetchList"
          @current-change="fetchList"
        />
      </div>
    </el-card>

    <!-- 触发部署对话框 -->
    <el-dialog
      v-model="triggerDialogVisible"
      title="触发部署"
      width="500px"
      destroy-on-close
    >
      <el-form ref="triggerFormRef" :model="triggerForm" :rules="triggerRules" label-width="100px">
        <!-- 选择项目 -->
        <el-form-item label="项目" prop="project_id">
          <el-select v-model="triggerForm.project_id" placeholder="请选择项目" style="width: 100%" @change="onProjectChange">
            <el-option
              v-for="p in projects"
              :key="p.id"
              :label="p.name"
              :value="p.id"
            />
          </el-select>
        </el-form-item>
        <!-- 选择构建（仅展示该项目下成功的构建） -->
        <el-form-item label="构建" prop="build_id">
          <el-select v-model="triggerForm.build_id" placeholder="请选择构建" style="width: 100%">
            <el-option
              v-for="b in projectBuilds"
              :key="b.id"
              :label="`#${b.build_number} - ${buildStatusText(b.status)}`"
              :value="b.id"
            />
          </el-select>
        </el-form-item>
        <!-- 部署策略选择 -->
        <el-form-item label="部署策略" prop="strategy">
          <el-select v-model="triggerForm.strategy" placeholder="请选择部署策略" style="width: 100%">
            <el-option label="滚动部署" value="rolling" />
            <el-option label="蓝绿部署" value="blue_green" />
            <el-option label="金丝雀部署" value="canary" />
            <el-option label="全量部署" value="full" />
          </el-select>
        </el-form-item>
        <!-- 部署配置（可选） -->
        <el-form-item label="部署配置" prop="config">
          <el-input
            v-model="triggerForm.config"
            type="textarea"
            :rows="3"
            placeholder="部署配置（可选，JSON 格式）"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="triggerDialogVisible = false">取 消</el-button>
        <el-button type="primary" :loading="triggering" @click="handleTrigger">触 发</el-button>
      </template>
    </el-dialog>

    <!-- 部署详情对话框 -->
    <el-dialog
      v-model="detailDialogVisible"
      title="部署详情"
      width="600px"
      destroy-on-close
    >
      <!-- 部署基本信息 -->
      <el-descriptions :column="2" border v-if="deployDetail.deploy">
        <el-descriptions-item label="ID">{{ deployDetail.deploy.id }}</el-descriptions-item>
        <el-descriptions-item label="项目ID">{{ deployDetail.deploy.project_id }}</el-descriptions-item>
        <el-descriptions-item label="构建ID">{{ deployDetail.deploy.build_id }}</el-descriptions-item>
        <el-descriptions-item label="策略">{{ strategyText(deployDetail.deploy.strategy) }}</el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag :type="deployStatusType(deployDetail.deploy.status)" size="small">
            {{ deployStatusText(deployDetail.deploy.status) }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="耗时">{{ formatDuration(deployDetail.deploy.duration) }}</el-descriptions-item>
        <el-descriptions-item label="开始时间" :span="2">{{ formatTime(deployDetail.deploy.started_at) }}</el-descriptions-item>
        <el-descriptions-item label="完成时间" :span="2">{{ formatTime(deployDetail.deploy.finished_at) }}</el-descriptions-item>
      </el-descriptions>

      <!-- 部署主机状态列表 -->
      <div v-if="deployDetail.hosts && deployDetail.hosts.length > 0" class="hosts-section">
        <h4>部署主机</h4>
        <el-table :data="deployDetail.hosts" stripe size="small">
          <el-table-column prop="host" label="主机" />
          <el-table-column prop="status" label="状态" width="120">
            <template #default="{ row }">
              <el-tag :type="deployStatusType(row.status)" size="small">
                {{ deployStatusText(row.status) }}
              </el-tag>
            </template>
          </el-table-column>
        </el-table>
      </div>
    </el-dialog>

    <EasyDeployWizard ref="easyDeployWizardRef" @success="fetchList" />
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { Upload, MagicStick } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { deployAPI, projectAPI, buildAPI } from '../api'
import EasyDeployWizard from './components/EasyDeployWizard.vue'

/** @type {import('vue').Ref<Array>} 部署列表数据 */
const list = ref([])
/** @type {import('vue').Ref<number>} 数据总条数 */
const total = ref(0)
/** @type {import('vue').Ref<number>} 当前页码 */
const page = ref(1)
/** @type {import('vue').Ref<number>} 每页条数 */
const size = ref(20)
/** @type {import('vue').Ref<string>} 状态筛选值 */
const statusFilter = ref('')
/** @type {import('vue').Ref<string>} 部署策略筛选值 */
const strategyFilter = ref('')
/** @type {import('vue').Ref<string>} 项目 ID 筛选值 */
const projectIdFilter = ref('')
/** @type {import('vue').Ref<Array>} 项目列表（用于下拉选择） */
const projects = ref([])
/** @type {import('vue').Ref<Array>} 当前选中项目对应的构建列表 */
const projectBuilds = ref([])
/** @type {import('vue').Ref<boolean>} 触发部署对话框显示状态 */
const triggerDialogVisible = ref(false)
/** @type {import('vue').Ref<boolean>} 触发按钮加载状态 */
const triggering = ref(false)
/** @type {import('vue').Ref} 触发部署表单组件引用 */
const triggerFormRef = ref(null)
/** @type {import('vue').Ref<boolean>} 详情对话框显示状态 */
const detailDialogVisible = ref(false)
/** @type {import('vue').Ref<Object>} 部署详情数据（含 deploy 和 hosts） */
const deployDetail = ref({ deploy: null, hosts: [] })
/** @type {import('vue').Ref} 一键部署向导组件引用 */
const easyDeployWizardRef = ref(null)

/** 触发部署表单数据 */
const triggerForm = reactive({
  project_id: '',
  build_id: '',
  strategy: '',
  config: ''
})

/** 触发部署表单验证规则 */
const triggerRules = {
  project_id: [{ required: true, message: '请选择项目', trigger: 'change' }],
  build_id: [{ required: true, message: '请选择构建', trigger: 'change' }],
  strategy: [{ required: true, message: '请选择部署策略', trigger: 'change' }]
}

/**
 * 部署策略到中文文本的映射
 * @param {string} strategy - 部署策略标识
 * @returns {string} 中文描述
 */
const strategyText = (strategy) => {
  const map = { rolling: '滚动部署', blue_green: '蓝绿部署', canary: '金丝雀部署', full: '全量部署' }
  return map[strategy] || strategy
}

/**
 * 部署状态到标签类型的映射
 * @param {string} status - 部署状态值
 * @returns {string} Element Plus Tag 组件的 type 值
 */
const deployStatusType = (status) => {
  const map = { pending: 'info', running: 'warning', success: 'success', failed: 'danger', rollback: 'warning' }
  return map[status] || 'info'
}

/**
 * 部署状态到中文文本的映射
 * @param {string} status - 部署状态值
 * @returns {string} 中文描述
 */
const deployStatusText = (status) => {
  const map = { pending: '等待中', running: '部署中', success: '成功', failed: '失败', rollback: '已回滚' }
  return map[status] || status
}

/**
 * 构建状态到中文文本的映射
 * @param {string} status - 构建状态值
 * @returns {string} 中文描述
 */
const buildStatusText = (status) => {
  const map = { pending: '等待中', running: '构建中', success: '成功', failed: '失败', cancelled: '已取消' }
  return map[status] || status
}

/**
 * 格式化耗时秒数为可读文本
 * @param {number} seconds - 耗时秒数
 * @returns {string} 格式化后的耗时文本（如 "2分30秒" 或 "45秒"）
 */
const formatDuration = (seconds) => {
  if (!seconds) return '-'
  const m = Math.floor(seconds / 60)
  const s = seconds % 60
  return m > 0 ? `${m}分${s}秒` : `${s}秒`
}

/**
 * 格式化时间戳为中文本地时间字符串
 * @param {string} t - ISO 时间字符串
 * @returns {string} 格式化后的本地时间字符串
 */
const formatTime = (t) => {
  if (!t) return '-'
  return new Date(t).toLocaleString('zh-CN')
}

/**
 * 加载项目列表
 * @description 获取所有项目用于下拉选择
 */
const fetchProjects = async () => {
  try {
    const res = await projectAPI.list({ size: 100 })
    projects.value = res.list || []
  } catch {}
}

/**
 * 加载部署列表数据
 * @description 根据分页、状态和项目筛选条件请求部署列表
 */
const fetchList = async () => {
  try {
    const res = await deployAPI.list({
      page: page.value,
      size: size.value,
      status: statusFilter.value || undefined,
      project_id: projectIdFilter.value || undefined
    })
    list.value = res.list || []
    total.value = res.total || 0
  } catch {}
}

/**
 * 项目选择变更时加载该项目的成功构建列表
 * @description 切换项目时清空已选构建，并请求该项目下成功的构建记录
 * @param {string|number} projectId - 选中的项目 ID
 */
const onProjectChange = async (projectId) => {
  triggerForm.build_id = ''
  projectBuilds.value = []
  if (!projectId) return
  try {
    const res = await buildAPI.list({ project_id: projectId, size: 50, status: 'success' })
    projectBuilds.value = res.list || []
  } catch {}
}

/**
 * 打开触发部署对话框
 * @description 重置表单和构建列表后显示对话框
 */
const showTriggerDialog = () => {
  Object.assign(triggerForm, { project_id: '', build_id: '', strategy: '', config: '' })
  projectBuilds.value = []
  triggerDialogVisible.value = true
}

/**
 * 确认触发部署
 * @description 验证表单后调用部署触发接口并刷新列表
 */
const handleTrigger = async () => {
  const valid = await triggerFormRef.value.validate().catch(() => false)
  if (!valid) return

  triggering.value = true
  try {
    await deployAPI.trigger(triggerForm)
    ElMessage.success('部署已触发')
    triggerDialogVisible.value = false
    fetchList()
  } catch {
  } finally {
    triggering.value = false
  }
}

/**
 * 打开部署详情对话框
 * @description 请求部署详情接口并展示详情弹窗
 * @param {Object} row - 当前行数据
 */
const showDetailDialog = async (row) => {
  try {
    const res = await deployAPI.get(row.id)
    deployDetail.value = res || { deploy: null, hosts: [] }
    detailDialogVisible.value = true
  } catch {}
}

/**
 * 回滚部署
 * @description 确认后调用回滚接口并刷新列表
 * @param {number} id - 部署记录 ID
 */
const handleRollback = async (id) => {
  try {
    await ElMessageBox.confirm('确定回滚该部署？此操作将恢复到之前的版本', '警告', { type: 'warning' })
    await deployAPI.rollback(id)
    ElMessage.success('回滚已触发')
    fetchList()
  } catch {}
}

const showEasyDeployWizard = () => {
  easyDeployWizardRef.value?.open()
}

onMounted(() => {
  fetchProjects()
  fetchList()
})
</script>

<style scoped>
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}

.toolbar-left {
  display: flex;
  gap: 12px;
}

.toolbar-right {
  display: flex;
  gap: 10px;
}

.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.hosts-section {
  margin-top: 20px;
}

.hosts-section h4 {
  margin-bottom: 12px;
  color: #303133;
}
</style>
