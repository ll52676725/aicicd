<!--
  @file 构建列表页面 BuildList.vue
  @description CI/CD 平台的构建记录管理页面，展示所有构建记录，
               支持按项目和状态筛选、手动触发构建、取消运行中的构建、
               对成功的构建触发部署，支持分页查询。
-->
<template>
  <div class="page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>构建记录</span>
          <div class="header-actions">
            <!-- 项目筛选下拉框 -->
            <el-select v-model="projectFilter" placeholder="筛选项目" clearable style="width: 200px; margin-right: 12px" @change="loadData">
              <el-option v-for="p in projects" :key="p.id" :label="p.name" :value="p.id" />
            </el-select>
            <!-- 构建状态筛选 -->
            <el-select v-model="statusFilter" placeholder="状态" clearable style="width: 140px; margin-right: 12px" @change="loadData">
              <el-option label="成功" value="success" />
              <el-option label="失败" value="failed" />
              <el-option label="运行中" value="running" />
              <el-option label="等待中" value="pending" />
              <el-option label="已取消" value="cancelled" />
            </el-select>
            <!-- 触发构建按钮 -->
            <el-button type="primary" @click="showTriggerDialog = true">
              <el-icon><Plus /></el-icon>
              触发构建
            </el-button>
          </div>
        </div>
      </template>

      <!-- 构建记录表格 -->
      <el-table :data="list" style="width: 100%" v-loading="loading">
        <el-table-column prop="build_number" label="构建号" width="90" />
        <!-- 项目列：通过 project_id 查找项目名称 -->
        <el-table-column label="项目" width="160">
          <template #default="{ row }">
            <el-tag type="info">{{ getProjectName(row.project_id) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="branch" label="分支" width="100" />
        <!-- Git 提交哈希列：截取前8位显示 -->
        <el-table-column prop="commit" label="提交" width="100">
          <template #default="{ row }">
            <span v-if="row.commit" class="commit-hash">{{ row.commit.slice(0, 8) }}</span>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <!-- 状态列：不同状态对应不同颜色标签 -->
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">
              {{ statusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="trigger_type" label="触发" width="80">
          <template #default="{ row }">
            {{ triggerText(row.trigger_type) }}
          </template>
        </el-table-column>
        <el-table-column prop="duration" label="耗时(秒)" width="100">
          <template #default="{ row }">
            {{ row.duration || '-' }}
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="160">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <!-- 操作列：详情、取消（运行中）、部署（成功） -->
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button type="primary" link @click="viewDetail(row)">详情</el-button>
            <el-button v-if="row.status === 'running'" type="warning" link @click="cancelBuild(row)">取消</el-button>
            <el-button v-if="row.status === 'success'" type="success" link @click="deploy(row)">部署</el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页组件 -->
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="size"
        :total="total"
        :page-sizes="[10, 20, 50, 100]"
        layout="total, sizes, prev, pager, next, jumper"
        @size-change="loadData"
        @current-change="loadData"
        style="margin-top: 16px; justify-content: flex-end"
      />
    </el-card>

    <!-- 触发构建对话框 -->
    <el-dialog v-model="showTriggerDialog" title="触发构建" width="500px" destroy-on-close>
      <el-form :model="triggerForm" :rules="triggerRules" ref="triggerFormRef" label-width="100px">
        <!-- 选择项目 -->
        <el-form-item label="选择项目" prop="project_id">
          <el-select v-model="triggerForm.project_id" style="width: 100%" @change="onProjectChange">
            <el-option v-for="p in projects" :key="p.id" :label="p.name" :value="p.id" />
          </el-select>
        </el-form-item>
        <!-- 选择流水线（可选） -->
        <el-form-item label="流水线">
          <el-select v-model="triggerForm.pipeline_id" style="width: 100%" clearable>
            <el-option
              v-for="p in projectPipelines"
              :key="p.id"
              :label="p.name"
              :value="p.id"
            />
          </el-select>
        </el-form-item>
        <!-- 分支输入（留空使用默认分支） -->
        <el-form-item label="分支">
          <el-input v-model="triggerForm.branch" placeholder="留空使用项目默认分支" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showTriggerDialog = false">取消</el-button>
        <el-button type="primary" :loading="triggering" @click="confirmTrigger">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { buildAPI, projectAPI, pipelineAPI, deployAPI } from '../api'

const router = useRouter()
/** @type {import('vue').Ref<Array>} 构建列表数据 */
const list = ref([])
/** @type {import('vue').Ref<Array>} 项目列表（用于下拉选择和名称映射） */
const projects = ref([])
/** @type {import('vue').Ref<Array>} 当前选中项目对应的流水线列表 */
const projectPipelines = ref([])
/** @type {import('vue').Ref<boolean>} 表格加载状态 */
const loading = ref(false)
/** @type {import('vue').Ref<number>} 数据总条数 */
const total = ref(0)
/** @type {import('vue').Ref<number>} 当前页码 */
const page = ref(1)
/** @type {import('vue').Ref<number>} 每页条数 */
const size = ref(10)
/** @type {import('vue').Ref<string>} 项目筛选值 */
const projectFilter = ref('')
/** @type {import('vue').Ref<string>} 状态筛选值 */
const statusFilter = ref('')

/** @type {import('vue').Ref<boolean>} 触发构建对话框显示状态 */
const showTriggerDialog = ref(false)
/** @type {import('vue').Ref<boolean>} 触发按钮加载状态 */
const triggering = ref(false)
/** @type {import('vue').Ref} 触发构建表单组件引用 */
const triggerFormRef = ref()

/** 触发构建表单数据 */
const triggerForm = reactive({
  project_id: null,
  pipeline_id: null,
  branch: ''
})

/** 触发构建表单验证规则 */
const triggerRules = {
  project_id: [{ required: true, message: '请选择项目', trigger: 'change' }]
}

/**
 * 加载项目列表
 * @description 获取所有项目用于下拉选择和名称映射
 */
const loadProjects = async () => {
  const result = await projectAPI.list({ page: 1, size: 100 })
  projects.value = result.list
}

/**
 * 加载构建列表数据
 * @description 根据分页、项目和状态筛选条件请求构建列表
 */
const loadData = async () => {
  loading.value = true
  try {
    const params = { page: page.value, size: size.value }
    if (projectFilter.value) params.project_id = projectFilter.value
    if (statusFilter.value) params.status = statusFilter.value
    const result = await buildAPI.list(params)
    list.value = result.list
    total.value = result.total
  } finally {
    loading.value = false
  }
}

/**
 * 根据 project_id 查找项目名称
 * @param {number} id - 项目 ID
 * @returns {string} 项目名称，未找到时返回 ID
 */
const getProjectName = (id) => projects.value.find(p => p.id === id)?.name || id

/** 构建状态到标签类型的映射 */
const statusType = (s) => ({ success: 'success', failed: 'danger', running: 'primary', pending: 'info', cancelled: 'warning' }[s] || 'info')
/** 构建状态到中文文本的映射 */
const statusText = (s) => ({ success: '成功', failed: '失败', running: '运行中', pending: '等待中', cancelled: '已取消' }[s] || s)
/** 触发方式到中文文本的映射 */
const triggerText = (t) => ({ manual: '手动', push: '推送', schedule: '定时', webhook: 'Webhook' }[t] || t)
/** 格式化时间戳 */
const formatTime = (t) => t ? new Date(t).toLocaleString() : '-'

/**
 * 项目选择变更时加载该项目的流水线列表
 * @param {number} projectId - 选中的项目 ID
 */
const onProjectChange = async (projectId) => {
  const result = await pipelineAPI.list({ project_id: projectId, page: 1, size: 100 })
  projectPipelines.value = result.list
}

/**
 * 跳转到构建详情页
 * @param {Object} row - 当前行数据
 */
const viewDetail = (row) => {
  router.push(`/builds/${row.id}`)
}

/**
 * 取消运行中的构建
 * @description 确认后调用取消构建接口并刷新列表
 * @param {Object} row - 当前行数据
 */
const cancelBuild = async (row) => {
  try {
    await ElMessageBox.confirm('确定取消该构建?', '提示', { type: 'warning' })
    await buildAPI.cancel(row.id)
    ElMessage.success('已取消')
    loadData()
  } catch (e) {}
}

/**
 * 对成功的构建触发部署
 * @description 查找项目部署方式后调用部署触发接口
 * @param {Object} row - 当前行数据
 */
const deploy = async (row) => {
  try {
    const project = projects.value.find(p => p.id === row.project_id)
    await deployAPI.trigger({
      build_id: row.id,
      project_id: row.project_id,
      strategy: project?.deploy_type || 'ssh'
    })
    ElMessage.success('部署已触发')
    router.push('/deploys')
  } catch (e) {}
}

/**
 * 确认触发构建
 * @description 验证表单后调用构建触发接口
 */
const confirmTrigger = async () => {
  try {
    await triggerFormRef.value.validate()
    triggering.value = true
    await buildAPI.trigger({
      project_id: triggerForm.project_id,
      pipeline_id: triggerForm.pipeline_id,
      branch: triggerForm.branch,
      trigger_type: 'manual'
    })
    ElMessage.success('构建已触发')
    showTriggerDialog.value = false
    loadData()
  } catch (e) {} finally {
    triggering.value = false
  }
}

onMounted(async () => {
  await loadProjects()
  loadData()
})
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
/* Git 提交哈希样式：等宽字体 + 灰色背景 */
.commit-hash {
  font-family: monospace;
  background: #f5f5f5;
  padding: 2px 6px;
  border-radius: 3px;
}
</style>
