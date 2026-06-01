<!--
  @file 流水线列表页面 PipelineList.vue
  @description CI/CD 平台的流水线管理页面，提供流水线列表展示、按项目筛选、
               新建/编辑/删除流水线、加载示例模板等功能，支持分页查询。
-->
<template>
  <div class="page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>流水线管理</span>
          <div class="header-actions">
            <!-- 项目筛选下拉框 -->
            <el-select v-model="projectFilter" placeholder="筛选项目" clearable style="width: 200px; margin-right: 12px" @change="loadData">
              <el-option v-for="p in projects" :key="p.id" :label="p.name" :value="p.id" />
            </el-select>
            <!-- 新建流水线按钮 -->
            <el-button type="primary" @click="showCreateDialog = true">
              <el-icon><Plus /></el-icon>
              新建流水线
            </el-button>
          </div>
        </div>
      </template>

      <!-- 流水线列表表格 -->
      <el-table :data="list" style="width: 100%" v-loading="loading">
        <el-table-column prop="name" label="流水线名称" min-width="140" />
        <el-table-column prop="description" label="描述" min-width="200" />
        <!-- 所属项目列：通过 project_id 查找项目名称 -->
        <el-table-column label="所属项目" width="140">
          <template #default="{ row }">
            <el-tag type="info">{{ getProjectName(row.project_id) }}</el-tag>
          </template>
        </el-table-column>
        <!-- 触发方式列 -->
        <el-table-column prop="trigger_type" label="触发方式" width="120">
          <template #default="{ row }">
            <el-tag size="small">{{ triggerText(row.trigger_type) }}</el-tag>
          </template>
        </el-table-column>
        <!-- 状态列：启用/禁用 -->
        <el-table-column prop="status" label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'" size="small">
              {{ row.status === 1 ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="160">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <!-- 操作列：详情、编辑、删除 -->
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button type="primary" link @click="viewDetail(row)">详情</el-button>
            <el-button type="success" link @click="editPipeline(row)">编辑</el-button>
            <el-button type="danger" link @click="deletePipeline(row)">删除</el-button>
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

    <!-- 新建/编辑流水线对话框 -->
    <el-dialog v-model="showCreateDialog" :title="isEdit ? '编辑流水线' : '新建流水线'" width="700px" destroy-on-close>
      <el-form :model="pipelineForm" :rules="pipelineRules" ref="pipelineFormRef" label-width="100px">
        <el-form-item label="流水线名称" prop="name">
          <el-input v-model="pipelineForm.name" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="pipelineForm.description" type="textarea" :rows="2" />
        </el-form-item>
        <!-- 所属项目选择 -->
        <el-form-item label="所属项目" prop="project_id">
          <el-select v-model="pipelineForm.project_id" style="width: 100%">
            <el-option v-for="p in projects" :key="p.id" :label="p.name" :value="p.id" />
          </el-select>
        </el-form-item>
        <!-- 触发方式选择 -->
        <el-form-item label="触发方式">
          <el-select v-model="pipelineForm.trigger_type" style="width: 100%">
            <el-option label="手动触发" value="manual" />
            <el-option label="代码推送" value="push" />
            <el-option label="定时任务" value="schedule" />
            <el-option label="Webhook" value="webhook" />
          </el-select>
        </el-form-item>
        <!-- 流水线 YAML 配置输入 -->
        <el-form-item label="流水线配置" prop="config">
          <el-input
            v-model="pipelineForm.config"
            type="textarea"
            :rows="16"
            placeholder="YAML格式流水线配置"
            style="font-family: monospace"
          />
          <!-- 加载示例模板按钮 -->
          <div style="margin-top: 8px">
            <el-button size="small" @click="loadTemplate">
              <el-icon><Document /></el-icon>
              加载示例
            </el-button>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreateDialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="savePipeline">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { pipelineAPI, projectAPI } from '../api'

const router = useRouter()
/** @type {import('vue').Ref<Array>} 流水线列表数据 */
const list = ref([])
/** @type {import('vue').Ref<Array>} 项目列表（用于下拉选择和名称映射） */
const projects = ref([])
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

/** @type {import('vue').Ref<boolean>} 新建/编辑对话框显示状态 */
const showCreateDialog = ref(false)
/** @type {import('vue').Ref<boolean>} 是否为编辑模式 */
const isEdit = ref(false)
/** @type {import('vue').Ref<number|null>} 编辑时的流水线 ID */
const editId = ref(null)
/** @type {import('vue').Ref<boolean>} 保存按钮加载状态 */
const saving = ref(false)
/** @type {import('vue').Ref} 流水线表单组件引用 */
const pipelineFormRef = ref()

/** 流水线表单数据 */
const pipelineForm = reactive({
  name: '',
  description: '',
  project_id: null,
  trigger_type: 'manual',
  config: ''
})

/** 表单验证规则 */
const pipelineRules = {
  name: [{ required: true, message: '请输入名称', trigger: 'blur' }],
  project_id: [{ required: true, message: '请选择项目', trigger: 'change' }],
  config: [{ required: true, message: '请输入配置', trigger: 'blur' }]
}

/** 流水线 YAML 示例模板，包含代码拉取、安装依赖、构建、部署四个阶段 */
const templateYAML = `pipeline:
  name: 前端项目部署
  triggers:
    - push:
        branches: [main, develop]
  
  stages:
    - name: 代码拉取
      type: git
      params:
        depth: 1
    
    - name: 安装依赖
      type: script
      commands:
        - npm install --registry=https://registry.npmmirror.com
    
    - name: 构建
      type: script
      commands:
        - npm run build
      artifacts:
        - dist/**
    
    - name: 部署
      type: deploy
      strategy: ssh
      target:
        hosts:
          - 192.168.1.100:22
        username: deploy
        key_path: ~/.ssh/id_rsa
      params:
        source: dist/
        target: /var/www/html
        post_commands:
          - systemctl reload nginx
`

/**
 * 加载示例模板
 * @description 将预定义的 YAML 模板填入配置输入框
 */
const loadTemplate = () => {
  pipelineForm.config = templateYAML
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
 * 加载流水线列表数据
 * @description 根据分页和项目筛选条件请求流水线列表
 */
const loadData = async () => {
  loading.value = true
  try {
    const params = { page: page.value, size: size.value }
    if (projectFilter.value) params.project_id = projectFilter.value
    const result = await pipelineAPI.list(params)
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

/**
 * 跳转到流水线详情页
 * @param {Object} row - 当前行数据
 */
const viewDetail = (row) => {
  router.push(`/pipelines/${row.id}`)
}

/**
 * 打开编辑流水线对话框
 * @description 将当前行数据填充到表单并切换为编辑模式
 * @param {Object} row - 当前行数据
 */
const editPipeline = (row) => {
  isEdit.value = true
  editId.value = row.id
  Object.assign(pipelineForm, row)
  showCreateDialog.value = true
}

/**
 * 保存流水线（新建或更新）
 * @description 验证表单后，根据 isEdit 状态调用创建或更新接口
 */
const savePipeline = async () => {
  try {
    await pipelineFormRef.value.validate()
    saving.value = true
    if (isEdit.value) {
      await pipelineAPI.update(editId.value, pipelineForm)
      ElMessage.success('更新成功')
    } else {
      await pipelineAPI.create(pipelineForm)
      ElMessage.success('创建成功')
    }
    showCreateDialog.value = false
    loadData()
  } catch (e) {} finally {
    saving.value = false
  }
}

/**
 * 删除流水线
 * @description 确认后调用删除接口并刷新列表
 * @param {Object} row - 当前行数据
 */
const deletePipeline = async (row) => {
  try {
    await ElMessageBox.confirm(`确定删除流水线 "${row.name}"?`, '提示', { type: 'warning' })
    await pipelineAPI.remove(row.id)
    ElMessage.success('删除成功')
    loadData()
  } catch (e) {}
}

/** 触发方式到中文文本的映射 */
const triggerText = (t) => ({ manual: '手动', push: '代码推送', schedule: '定时', webhook: 'Webhook' }[t] || t)
/** 格式化时间戳 */
const formatTime = (t) => t ? new Date(t).toLocaleString() : '-'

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
</style>
