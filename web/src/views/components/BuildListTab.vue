<!--
  @file 构建列表标签页组件 BuildListTab.vue
  @description 用于在项目详情页和流水线详情页中展示构建记录列表。
               支持按 projectId 或 pipelineId 筛选，当属性变化时自动重新加载数据。
-->
<template>
  <div class="tab-content">
    <!-- 构建记录表格 -->
    <el-table :data="list" style="width: 100%" v-loading="loading">
      <el-table-column prop="build_number" label="构建号" width="100" />
      <el-table-column prop="branch" label="分支" width="100" />
      <!-- 状态列：不同状态对应不同颜色标签 -->
      <el-table-column prop="status" label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="statusType(row.status)" size="small">
            {{ statusText(row.status) }}
          </el-tag>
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
      <!-- 操作列：跳转构建详情 -->
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button type="primary" link @click="$router.push(`/builds/${row.id}`)">详情</el-button>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>

<script setup>
import { ref, onMounted, watch } from 'vue'
import { buildAPI } from '../../api'

/**
 * 组件属性定义
 * @property {number|null} projectId - 所属项目 ID（可选）
 * @property {number|null} pipelineId - 所属流水线 ID（可选）
 */
const props = defineProps({
  projectId: { type: Number, default: null },
  pipelineId: { type: Number, default: null }
})

/** @type {import('vue').Ref<Array>} 构建列表数据 */
const list = ref([])
/** @type {import('vue').Ref<boolean>} 表格加载状态 */
const loading = ref(false)

/** 构建状态到标签类型的映射 */
const statusType = (s) => ({ success: 'success', failed: 'danger', running: 'primary', pending: 'info', cancelled: 'warning' }[s] || 'info')
/** 构建状态到中文文本的映射 */
const statusText = (s) => ({ success: '成功', failed: '失败', running: '运行中', pending: '等待中', cancelled: '已取消' }[s] || s)
/** 格式化时间戳 */
const formatTime = (t) => t ? new Date(t).toLocaleString() : '-'

/**
 * 加载构建列表数据
 * @description 根据 projectId 或 pipelineId 筛选条件请求构建列表
 */
const loadData = async () => {
  loading.value = true
  try {
    const params = { page: 1, size: 50 }
    if (props.projectId) params.project_id = props.projectId
    if (props.pipelineId) params.pipeline_id = props.pipelineId
    const result = await buildAPI.list(params)
    list.value = result.list || []
  } finally {
    loading.value = false
  }
}

onMounted(loadData)
// 监听 projectId 和 pipelineId 变化，自动重新加载数据
watch([() => props.projectId, () => props.pipelineId], loadData)
</script>
