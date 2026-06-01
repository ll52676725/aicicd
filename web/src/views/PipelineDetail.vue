<!--
  @file 流水线详情页面 PipelineDetail.vue
  @description 展示单条流水线的详细信息和配置 YAML 内容，
               支持触发构建和查看构建历史。
-->
<template>
  <div class="page">
    <!-- 流水线基本信息卡片 -->
    <el-card v-if="pipeline">
      <template #header>
        <div class="card-header">
          <div>
            <h3 style="margin: 0">{{ pipeline.name }}</h3>
            <!-- 触发方式标签 -->
            <el-tag type="info" style="margin-top: 8px">{{ triggerText(pipeline.trigger_type) }}</el-tag>
          </div>
          <div>
            <!-- 触发构建按钮 -->
            <el-button type="success" @click="triggerBuild">
              <el-icon><VideoPlay /></el-icon>
              触发构建
            </el-button>
            <el-button @click="$router.back()">返回</el-button>
          </div>
        </div>
      </template>

      <!-- 流水线属性描述列表 -->
      <el-descriptions :column="2" border>
        <el-descriptions-item label="流水线ID">{{ pipeline.id }}</el-descriptions-item>
        <el-descriptions-item label="所属项目ID">{{ pipeline.project_id }}</el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag :type="pipeline.status === 1 ? 'success' : 'danger'">
            {{ pipeline.status === 1 ? '启用' : '禁用' }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="创建时间">{{ formatTime(pipeline.created_at) }}</el-descriptions-item>
        <el-descriptions-item label="描述" :span="2">{{ pipeline.description || '无' }}</el-descriptions-item>
      </el-descriptions>
    </el-card>

    <!-- Tab 切换：配置详情和构建历史 -->
    <el-tabs v-model="activeTab" style="margin-top: 20px">
      <!-- YAML 配置详情展示 -->
      <el-tab-pane label="配置详情" name="config">
        <el-card>
          <pre class="config-yaml">{{ pipeline?.config }}</pre>
        </el-card>
      </el-tab-pane>
      <!-- 构建历史列表 -->
      <el-tab-pane label="构建历史" name="builds">
        <BuildListTab :pipeline-id="pipelineId" />
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { pipelineAPI, buildAPI } from '../api'

const route = useRoute()
const router = useRouter()
/** @type {number} 从路由参数获取的流水线 ID */
const pipelineId = Number(route.params.id)

/** @type {import('vue').Ref<Object|null>} 流水线详情数据 */
const pipeline = ref(null)
/** @type {import('vue').Ref<string>} 当前激活的 Tab 名称 */
const activeTab = ref('config')

/** 触发方式到中文文本的映射 */
const triggerText = (t) => ({ manual: '手动', push: '代码推送', schedule: '定时', webhook: 'Webhook' }[t] || t)
/** 格式化时间戳 */
const formatTime = (t) => t ? new Date(t).toLocaleString() : '-'

/**
 * 加载流水线详情
 * @description 请求流水线详情接口
 */
const loadPipeline = async () => {
  pipeline.value = await pipelineAPI.get(pipelineId)
}

/**
 * 触发构建
 * @description 基于该流水线所属项目触发一次构建，并自动切换到构建历史 Tab
 */
const triggerBuild = async () => {
  await buildAPI.trigger({ project_id: pipeline.value.project_id, pipeline_id: pipelineId })
  ElMessage.success('构建已触发')
  activeTab.value = 'builds'
}

onMounted(loadPipeline)
</script>

<script>
import BuildListTab from './components/BuildListTab.vue'
export default { components: { BuildListTab } }
</script>

<style scoped>
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
/* YAML 配置代码块样式：深色背景 + 等宽字体 */
.config-yaml {
  background: #282c34;
  color: #abb2bf;
  padding: 20px;
  border-radius: 6px;
  font-family: 'Fira Code', monospace;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  overflow-x: auto;
  margin: 0;
}
</style>
