<template>
  <el-dialog
    v-model="visible"
    title="🚀 一键部署向导"
    width="700px"
    :close-on-click-modal="false"
    :close-on-press-escape="false"
    destroy-on-close
    @close="handleClose"
  >
    <div class="wizard-container">
      <el-steps :active="currentStep" finish-status="success" simple>
        <el-step title="选择项目" />
        <el-step title="选择模板" />
        <el-step title="简单配置" />
        <el-step title="确认部署" />
      </el-steps>

      <div class="step-content">
        <div v-if="currentStep === 0" class="step-0">
          <h4>👋 欢迎使用一键部署！</h4>
          <p class="tip">选择您要部署的项目，我们会帮您完成剩下的工作。</p>
          
          <el-form-item label="选择项目" required>
            <el-select v-model="selectedProjectId" placeholder="请选择要部署的项目" style="width: 100%" @change="onProjectChange">
              <el-option
                v-for="p in projects"
                :key="p.id"
                :label="p.name"
                :value="p.id"
              />
            </el-select>
          </el-form-item>

          <el-form-item v-if="selectedProject" label="项目类型">
            <el-tag :type="projectTypeTag(selectedProject.type)">{{ projectTypeText(selectedProject.type) }}</el-tag>
          </el-form-item>

          <el-form-item v-if="selectedProjectId" label="选择构建" required>
            <el-select v-model="selectedBuildId" placeholder="请选择成功的构建版本" style="width: 100%">
              <el-option
                v-for="b in projectBuilds"
                :key="b.id"
                :label="`#${b.build_number} - ${buildStatusText(b.status)}`"
                :value="b.id"
              />
            </el-select>
          </el-form-item>
        </div>

        <div v-if="currentStep === 1" class="step-1">
          <h4>📋 选择部署模板</h4>
          <p class="tip">根据您的项目类型，我们推荐了以下模板，点击选择即可。</p>
          
          <div class="template-grid">
            <div
              v-for="t in templates"
              :key="t.id"
              class="template-card"
              :class="{ active: selectedTemplate?.id === t.id }"
              @click="selectTemplate(t)"
            >
              <div class="template-icon">{{ t.icon }}</div>
              <div class="template-name">{{ t.name }}</div>
              <div class="template-desc">{{ t.description }}</div>
            </div>
          </div>

          <div v-if="aiEnabled" class="ai-section">
            <el-divider>或者</el-divider>
            <el-checkbox v-model="useAI">
              🤖 使用 AI 智能生成配置（根据您的项目特点定制）
            </el-checkbox>
          </div>
        </div>

        <div v-if="currentStep === 2" class="step-2">
          <h4>⚙️ 简单配置</h4>
          <p class="tip">只需要填写几个简单的参数，其他的我们会自动处理。</p>
          
          <el-form :model="simpleConfig" label-width="100px">
            <el-form-item label="应用名称">
              <el-input v-model="simpleConfig.project_name" placeholder="例如：my-website" />
            </el-form-item>
            
            <el-form-item label="访问端口">
              <el-input-number v-model="simpleConfig.port" :min="1" :max="65535" style="width: 100%" />
              <div class="form-tip">这是您访问网站时使用的端口号</div>
            </el-form-item>

            <el-form-item v-if="useAI && aiEnabled" label="技术栈描述">
              <el-input 
                v-model="simpleConfig.tech_stack" 
                type="textarea" 
                :rows="2" 
                placeholder="例如：Vue3 + Vite，使用 Node.js 18 构建"
              />
              <div class="form-tip">帮助 AI 更好地理解您的项目（可选）</div>
            </el-form-item>
          </el-form>

          <el-button 
            type="primary" 
            :icon="MagicStick" 
            :loading="generating"
            @click="generateConfig"
            style="margin-top: 10px"
          >
            {{ generating ? '正在生成配置...' : '✨ 自动生成配置' }}
          </el-button>
        </div>

        <div v-if="currentStep === 3" class="step-3">
          <h4>✅ 确认部署</h4>
          <p class="tip">以下是即将使用的配置，确认无误后点击开始部署。</p>
          
          <div class="config-preview">
            <div class="config-header">
              <span>📄 部署配置</span>
              <div class="config-actions">
                <el-button size="small" :icon="Edit" @click="editingConfig = !editingConfig">
                  {{ editingConfig ? '完成编辑' : '编辑' }}
                </el-button>
                <el-button size="small" :icon="QuestionFilled" @click="showExplanation = !showExplanation">
                  {{ showExplanation ? '隐藏解释' : '🤔 这是什么？' }}
                </el-button>
              </div>
            </div>
            
            <el-input
              v-if="editingConfig"
              v-model="generatedConfig"
              type="textarea"
              :rows="12"
              class="config-editor"
            />
            <pre v-else class="config-display">{{ generatedConfig }}</pre>

            <div v-if="showExplanation" class="explanation-box">
              <div class="explanation-title">💡 配置说明</div>
              <div v-if="explaining" class="loading-text">
                <el-icon class="is-loading"><Loading /></el-icon>
                AI 正在为您解释配置...
              </div>
              <div v-else class="explanation-content" v-html="formatExplanation(explanation)"></div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="dialog-footer">
        <el-button v-if="currentStep > 0" @click="prevStep">上一步</el-button>
        <el-button v-if="currentStep < 3" type="primary" @click="nextStep" :disabled="!canProceed">
          下一步
        </el-button>
        <el-button v-if="currentStep === 3" type="primary" :loading="deploying" @click="startDeploy">
          🚀 开始部署
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup>
import { ref, reactive, computed, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { MagicStick, Edit, QuestionFilled, Loading } from '@element-plus/icons-vue'
import { deployAPI, deployHelperAPI, projectAPI, buildAPI } from '../../api'

const emit = defineEmits(['success', 'close'])

const visible = ref(false)
const currentStep = ref(0)
const projects = ref([])
const projectBuilds = ref([])
const templates = ref([])
const aiEnabled = ref(false)

const selectedProjectId = ref('')
const selectedBuildId = ref('')
const selectedTemplate = ref(null)
const useAI = ref(false)
const generating = ref(false)
const editingConfig = ref(false)
const showExplanation = ref(false)
const explaining = ref(false)
const deploying = ref(false)

const generatedConfig = ref('')
const explanation = ref('')

const simpleConfig = reactive({
  project_name: '',
  project_type: '',
  port: '8080',
  template_id: '',
  tech_stack: ''
})

const selectedProject = computed(() => {
  return projects.value.find(p => p.id == selectedProjectId.value)
})

const canProceed = computed(() => {
  switch (currentStep.value) {
    case 0:
      return selectedProjectId.value && selectedBuildId.value
    case 1:
      return selectedTemplate.value || useAI.value
    case 2:
      return simpleConfig.port && simpleConfig.project_name
    default:
      return true
  }
})

const projectTypeText = (type) => {
  const map = { frontend: '前端项目', backend: '后端项目', static: '静态网站', database: '数据库服务' }
  return map[type] || type
}

const projectTypeTag = (type) => {
  const map = { frontend: 'success', backend: 'primary', static: 'info', database: 'warning' }
  return map[type] || 'info'
}

const buildStatusText = (status) => {
  const map = { pending: '等待中', running: '构建中', success: '成功', failed: '失败', cancelled: '已取消' }
  return map[status] || status
}

const formatExplanation = (text) => {
  if (!text) return ''
  return text.replace(/\n/g, '<br>')
}

const open = async () => {
  visible.value = true
  currentStep.value = 0
  await loadProjects()
  await loadTemplates()
  await checkAIStatus()
}

const loadProjects = async () => {
  try {
    const res = await projectAPI.list({ size: 100 })
    projects.value = res.list || []
  } catch (e) {
    console.error('加载项目失败', e)
  }
}

const loadTemplates = async (type) => {
  try {
    const res = await deployHelperAPI.getTemplates(type ? { type } : {})
    templates.value = res || []
  } catch (e) {
    console.error('加载模板失败', e)
  }
}

const checkAIStatus = async () => {
  try {
    const res = await deployHelperAPI.getAIStatus()
    aiEnabled.value = res?.enabled || false
  } catch (e) {
    aiEnabled.value = false
  }
}

const onProjectChange = async (projectId) => {
  selectedBuildId.value = ''
  projectBuilds.value = []
  selectedTemplate.value = null
  
  if (!projectId) return
  
  const project = projects.value.find(p => p.id == projectId)
  if (project) {
    simpleConfig.project_type = project.type
    simpleConfig.project_name = project.name.toLowerCase().replace(/[^a-z0-9]/g, '-')
    await loadTemplates(project.type)
    
    if (templates.value.length > 0) {
      selectedTemplate.value = templates.value[0]
      simpleConfig.template_id = templates.value[0].id
      simpleConfig.port = extractPort(templates.value[0].config_yaml) || '8080'
    }
  }
  
  try {
    const res = await buildAPI.list({ project_id: projectId, size: 50, status: 'success' })
    projectBuilds.value = res.list || []
  } catch (e) {
    console.error('加载构建列表失败', e)
  }
}

const extractPort = (yaml) => {
  const match = yaml.match(/ports:\s*\n\s*-\s*"?(\d+):/)
  return match ? match[1] : null
}

const selectTemplate = (template) => {
  selectedTemplate.value = template
  simpleConfig.template_id = template.id
  simpleConfig.port = extractPort(template.config_yaml) || '8080'
}

const generateConfig = async () => {
  generating.value = true
  try {
    const res = await deployHelperAPI.generateConfig({
      project_name: simpleConfig.project_name,
      project_type: simpleConfig.project_type,
      port: simpleConfig.port,
      template_id: simpleConfig.template_id,
      tech_stack: simpleConfig.tech_stack,
      use_ai: useAI.value
    })
    generatedConfig.value = res.config
    ElMessage.success('配置生成成功！')
    
    if (showExplanation.value) {
      await getExplanation()
    }
  } catch (e) {
    ElMessage.error('配置生成失败')
  } finally {
    generating.value = false
  }
}

const getExplanation = async () => {
  explaining.value = true
  try {
    const res = await deployHelperAPI.explainConfig({ config: generatedConfig.value })
    explanation.value = res.explanation
  } catch (e) {
    explanation.value = '获取解释失败，请稍后重试'
  } finally {
    explaining.value = false
  }
}

watch(showExplanation, (val) => {
  if (val && !explanation.value && generatedConfig.value) {
    getExplanation()
  }
})

const nextStep = () => {
  if (currentStep.value === 2 && !generatedConfig.value) {
    generateConfig().then(() => {
      currentStep.value++
    })
  } else {
    currentStep.value++
  }
}

const prevStep = () => {
  currentStep.value--
}

const startDeploy = async () => {
  deploying.value = true
  try {
    await deployAPI.trigger({
      project_id: selectedProjectId.value,
      build_id: selectedBuildId.value,
      strategy: 'full',
      config: generatedConfig.value
    })
    ElMessage.success('🎉 部署已触发！请在部署列表查看进度')
    emit('success')
    visible.value = false
  } catch (e) {
    ElMessage.error('部署触发失败')
  } finally {
    deploying.value = false
  }
}

const handleClose = () => {
  currentStep.value = 0
  selectedProjectId.value = ''
  selectedBuildId.value = ''
  selectedTemplate.value = null
  useAI.value = false
  generatedConfig.value = ''
  explanation.value = ''
  showExplanation.value = false
  editingConfig.value = false
  emit('close')
}

defineExpose({ open })
</script>

<style scoped>
.wizard-container {
  padding: 20px 0;
}

.step-content {
  margin-top: 30px;
  min-height: 350px;
}

.step-content h4 {
  margin: 0 0 10px 0;
  color: #303133;
  font-size: 16px;
}

.tip {
  color: #909399;
  margin-bottom: 20px;
  font-size: 14px;
}

.form-tip {
  color: #909399;
  font-size: 12px;
  margin-top: 5px;
}

.template-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
  margin-bottom: 20px;
}

.template-card {
  border: 2px solid #e4e7ed;
  border-radius: 8px;
  padding: 15px;
  cursor: pointer;
  transition: all 0.3s;
}

.template-card:hover {
  border-color: #409eff;
  background: #f5f7fa;
}

.template-card.active {
  border-color: #409eff;
  background: #ecf5ff;
}

.template-icon {
  font-size: 28px;
  margin-bottom: 8px;
}

.template-name {
  font-weight: bold;
  color: #303133;
  margin-bottom: 4px;
}

.template-desc {
  font-size: 12px;
  color: #909399;
  line-height: 1.4;
}

.ai-section {
  margin-top: 20px;
  padding: 15px;
  background: #f5f7fa;
  border-radius: 8px;
}

.config-preview {
  border: 1px solid #e4e7ed;
  border-radius: 8px;
  overflow: hidden;
}

.config-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 15px;
  background: #f5f7fa;
  border-bottom: 1px solid #e4e7ed;
}

.config-display {
  margin: 0;
  padding: 15px;
  background: #1e1e1e;
  color: #d4d4d4;
  font-size: 13px;
  line-height: 1.6;
  max-height: 300px;
  overflow: auto;
}

.config-editor {
  :deep(textarea) {
    font-family: monospace;
    font-size: 13px;
  }
}

.explanation-box {
  border-top: 1px solid #e4e7ed;
  padding: 15px;
  background: #fdf6ec;
}

.explanation-title {
  font-weight: bold;
  color: #e6a23c;
  margin-bottom: 10px;
}

.explanation-content {
  color: #606266;
  font-size: 14px;
  line-height: 1.8;
}

.loading-text {
  color: #909399;
  display: flex;
  align-items: center;
  gap: 8px;
}

.dialog-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
</style>
