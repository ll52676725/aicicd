<!--
  @file 流水线列表标签页组件 PipelineListTab.vue
  @description 用于在项目详情页中展示指定项目下的流水线列表。
               支持新建流水线、触发构建、删除流水线等操作，通过事件向父组件通信。
               当 projectId 属性变化时自动重新加载数据。
-->
<template>
  <div class="tab-content">
    <!-- 新建流水线按钮，通过 create 事件通知父组件 -->
    <el-button type="primary" size="small" style="margin-bottom: 16px" @click="$emit('create')">
      <el-icon><Plus /></el-icon>
      新建流水线
    </el-button>
    <!-- 流水线列表表格 -->
    <el-table :data="list" style="width: 100%" v-loading="loading">
      <el-table-column prop="name" label="流水线名称" />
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
      <!-- 操作列：详情、构建（trigger 事件）、删除（delete 事件） -->
      <el-table-column label="操作" width="180">
        <template #default="{ row }">
          <el-button type="primary" link @click="$router.push(`/pipelines/${row.id}`)">详情</el-button>
          <el-button type="success" link @click="$emit('trigger', row)">构建</el-button>
          <el-button type="danger" link @click="$emit('delete', row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>

<script setup>
import { ref, onMounted, watch } from 'vue'
import { pipelineAPI } from '../../api'

/**
 * 组件属性定义
 * @property {number} projectId - 所属项目 ID（必填）
 */
const props = defineProps({
  projectId: { type: Number, required: true }
})

/**
 * 组件事件定义
 * @event create - 新建流水线
 * @event trigger - 触发构建，参数为流水线行数据
 * @event delete - 删除流水线，参数为流水线行数据
 */
defineEmits(['create', 'trigger', 'delete'])

/** @type {import('vue').Ref<Array>} 流水线列表数据 */
const list = ref([])
/** @type {import('vue').Ref<boolean>} 表格加载状态 */
const loading = ref(false)

/** 触发方式到中文文本的映射 */
const triggerText = (t) => ({ manual: '手动', push: '代码推送', schedule: '定时', webhook: 'Webhook' }[t] || t)
/** 格式化时间戳 */
const formatTime = (t) => t ? new Date(t).toLocaleString() : '-'

/**
 * 加载流水线列表数据
 * @description 根据 projectId 请求该项目下的所有流水线
 */
const loadData = async () => {
  loading.value = true
  try {
    const result = await pipelineAPI.list({ project_id: props.projectId, page: 1, size: 100 })
    list.value = result.list || []
  } finally {
    loading.value = false
  }
}

onMounted(loadData)
// 监听 projectId 变化，自动重新加载数据
watch(() => props.projectId, loadData)
</script>
