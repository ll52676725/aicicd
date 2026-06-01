<!--
  @file 项目详情页面 ProjectDetail.vue
  @description 展示单个项目的详细信息，包括基本信息描述、流水线列表、构建历史和部署配置。
               通过 Tab 切换不同子视图，支持触发构建和保存部署配置。
-->
<template>
  <div class="page">
    <!-- 项目基本信息卡片 -->
    <el-card v-if="project">
      <template #header>
        <div class="card-header">
          <div>
            <h3 style="margin: 0">{{ project.name }}</h3>
            <el-tag :type="typeColor(project.type)" style="margin-top: 8px">{{ typeText(project.type) }}</el-tag>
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

      <!-- 项目属性描述列表 -->
      <el-descriptions :column="2" border>
        <el-descriptions-item label="项目ID">{{ project.id }}</el-descriptions-item>
        <el-descriptions-item label="部署方式">
          <el-tag>{{ deployTypeText(project.deploy_type) }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="Git地址" :span="2">{{ project.git_url }}</el-descriptions-item>
        <el-descriptions-item label="默认分支">{{ project.git_branch }}</el-descriptions-item>
        <el-descriptions-item label="认证方式">{{ authTypeText(project.git_auth_type) }}</el-descriptions-item>
        <el-descriptions-item label="描述" :span="2">{{ project.description || '无' }}</el-descriptions-item>
      </el-descriptions>
    </el-card>

    <!-- Tab 切换区域：流水线、构建历史、部署配置 -->
    <el-tabs v-model="activeTab" style="margin-top: 20px">
      <!-- 流水线列表 Tab -->
      <el-tab-pane label="流水线" name="pipelines">
        <PipelineListTab :project-id="projectId" />
      </el-tab-pane>
      <!-- 构建历史 Tab -->
      <el-tab-pane label="构建历史" name="builds">
        <BuildListTab :project-id="projectId" />
      </el-tab-pane>
      <!-- 部署配置编辑 Tab -->
      <el-tab-pane label="部署配置" name="deploy">
        <el-card>
          <el-input
            v-model="deployConfig"
            type="textarea"
            :rows="20"
            placeholder="YAML格式部署配置"
            style="font-family: monospace"
          />
          <div style="margin-top: 12px">
            <el-button type="primary" @click="saveDeployConfig">保存配置</el-button>
          </div>
        </el-card>
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { projectAPI, buildAPI } from '../api'

const route = useRoute()
const router = useRouter()
/** @type {number} 从路由参数获取的项目 ID */
const projectId = Number(route.params.id)

/** @type {import('vue').Ref<Object|null>} 项目详情数据 */
const project = ref(null)
/** @type {import('vue').Ref<string>} 当前激活的 Tab 名称 */
const activeTab = ref('pipelines')
/** @type {import('vue').Ref<string>} 部署配置 YAML 文本 */
const deployConfig = ref('')

/** 项目类型到标签颜色的映射 */
const typeColor = (t) => ({ frontend: 'primary', backend: 'success', fullstack: 'warning' }[t] || 'info')
/** 项目类型到中文文本的映射 */
const typeText = (t) => ({ frontend: '前端', backend: '后端', fullstack: '全栈' }[t] || t)
/** 部署方式到中文文本的映射 */
const deployTypeText = (t) => ({ ssh: 'SSH集群', docker: 'Docker', k8s: 'K8s' }[t] || t)
/** Git 认证方式到中文文本的映射 */
const authTypeText = (t) => ({ none: '无需认证', password: '用户名密码', ssh_key: 'SSH密钥' }[t] || t)

/**
 * 加载项目详情
 * @description 请求项目详情接口，并初始化部署配置文本
 */
const loadProject = async () => {
  project.value = await projectAPI.get(projectId)
  deployConfig.value = project.value.deploy_config || ''
}

/**
 * 保存部署配置
 * @description 将编辑后的 YAML 配置提交到后端保存
 */
const saveDeployConfig = async () => {
  await projectAPI.update(projectId, { deploy_config: deployConfig.value })
  ElMessage.success('配置已保存')
}

/**
 * 触发项目构建
 * @description 使用项目默认分支触发一次构建，并自动切换到构建历史 Tab
 */
const triggerBuild = async () => {
  await buildAPI.trigger({ project_id: projectId, branch: project.value.git_branch })
  ElMessage.success('构建已触发')
  activeTab.value = 'builds'
}

onMounted(loadProject)
</script>

<script>
import PipelineListTab from './components/PipelineListTab.vue'
import BuildListTab from './components/BuildListTab.vue'

export default {
  components: { PipelineListTab, BuildListTab }
}
</script>

<style scoped>
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
</style>
