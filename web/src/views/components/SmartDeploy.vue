<template>
  <el-dialog
    v-model="visible"
    title="🧠 智能部署助手"
    width="800px"
    :close-on-click-modal="false"
    :close-on-press-escape="false"
    destroy-on-close
    @close="handleClose"
  >
    <div class="smart-deploy-container">
      <el-steps :active="currentStep" finish-status="success" simple>
        <el-step title="输入仓库" />
        <el-step title="代码分析" />
        <el-step title="部署方案" />
        <el-step title="确认执行" />
      </el-steps>

      <div class="step-content">
        <div v-if="currentStep === 0" class="step-0">
          <div class="step-header">
            <h4>📋 提供代码仓库地址</h4>
            <p class="tip">输入您的 Git 仓库地址，我们会自动分析代码并生成部署方案。</p>
          </div>

          <el-form :model="repoForm" label-width="100px" style="margin-top: 20px">
            <el-form-item label="仓库地址" required>
              <el-input v-model="repoForm.git_url" placeholder="https://github.com/user/repo.git" clearable>
                <template #prefix>
                  <el-icon><Link /></el-icon>
                </template>
              </el-input>
            </el-form-item>

            <el-form-item label="分支">
              <el-input v-model="repoForm.git_branch" placeholder="main" style="width: 200px" />
            </el-form-item>

            <el-form-item label="认证方式">
              <el-radio-group v-model="repoForm.git_auth_type">
                <el-radio value="none">无需认证</el-radio>
                <el-radio value="password">用户名密码</el-radio>
                <el-radio value="ssh_key">SSH密钥</el-radio>
              </el-radio-group>
            </el-form-item>

            <template v-if="repoForm.git_auth_type === 'password'">
              <el-row :gutter="16">
                <el-col :span="12">
                  <el-form-item label="用户名">
                    <el-input v-model="repoForm.git_username" placeholder="Git 用户名" />
                  </el-form-item>
                </el-col>
                <el-col :span="12">
                  <el-form-item label="密码">
                    <el-input v-model="repoForm.git_password" type="password" show-password placeholder="密码或Token" />
                  </el-form-item>
                </el-col>
              </el-row>
            </template>

            <el-form-item v-if="repoForm.git_auth_type === 'ssh_key'" label="私钥路径">
              <el-input v-model="repoForm.git_key_path" placeholder="~/.ssh/id_rsa" />
            </el-form-item>

            <el-form-item label="补充说明">
              <el-input v-model="repoForm.description" type="textarea" :rows="3" placeholder="用自然语言描述您的部署需求，例如：&#10;- 这是一个Vue3前端项目，需要部署到Docker&#10;- 使用pnpm管理依赖&#10;- 需要配置Nginx反向代理" />
              <div class="form-tip">AI会根据您的描述优化部署方案</div>
            </el-form-item>
          </el-form>
        </div>

        <div v-if="currentStep === 1" class="step-1">
          <div v-if="analyzing" class="loading-state">
            <el-icon class="is-loading" :size="48"><Loading /></el-icon>
            <h4>🔍 正在分析代码仓库...</h4>
            <p class="tip">系统正在克隆仓库并分析代码结构，请稍候</p>
            <div class="loading-steps">
              <div :class="['loading-step', { active: analyzeProgress >= 1, done: analyzeProgress > 1 }]">
                <el-icon v-if="analyzeProgress > 1" color="#67c23a"><CircleCheck /></el-icon>
                <el-icon v-else-if="analyzeProgress === 1" class="is-loading" color="#409eff"><Loading /></el-icon>
                <span v-else class="step-num">1</span>
                <span>克隆代码仓库</span>
              </div>
              <div :class="['loading-step', { active: analyzeProgress >= 2, done: analyzeProgress > 2 }]">
                <el-icon v-if="analyzeProgress > 2" color="#67c23a"><CircleCheck /></el-icon>
                <el-icon v-else-if="analyzeProgress === 2" class="is-loading" color="#409eff"><Loading /></el-icon>
                <span v-else class="step-num">2</span>
                <span>扫描文件结构</span>
              </div>
              <div :class="['loading-step', { active: analyzeProgress >= 3, done: analyzeProgress > 3 }]">
                <el-icon v-if="analyzeProgress > 3" color="#67c23a"><CircleCheck /></el-icon>
                <el-icon v-else-if="analyzeProgress === 3" class="is-loading" color="#409eff"><Loading /></el-icon>
                <span v-else class="step-num">3</span>
                <span>识别技术栈</span>
              </div>
            </div>
          </div>

          <div v-else-if="analysisResult" class="analysis-result">
            <div class="result-header">
              <h4>✅ 代码分析完成</h4>
              <div class="header-tags">
                <el-tag :type="projectTypeTag(analysisResult.project_type)" size="large">
                  {{ projectTypeText(analysisResult.project_type) }}
                </el-tag>
                <el-tag v-if="analysisResult.multi_module" type="danger" size="large">多模块</el-tag>
                <el-tag v-if="hasPotentialIssues" type="warning" size="large">
                  {{ analysisResult.potential_issues?.length || 0 }} 个潜在问题
                </el-tag>
              </div>
            </div>

            <el-descriptions :column="2" border style="margin-top: 16px">
              <el-descriptions-item label="编程语言">{{ analysisResult.language }}</el-descriptions-item>
              <el-descriptions-item label="框架">{{ analysisResult.framework || '未识别' }}</el-descriptions-item>
              <el-descriptions-item label="构建工具">{{ analysisResult.build_tool }}</el-descriptions-item>
              <el-descriptions-item label="默认端口">{{ analysisResult.port || '-' }}</el-descriptions-item>
              <el-descriptions-item label="产出目录">{{ analysisResult.output_dir || '-' }}</el-descriptions-item>
              <el-descriptions-item label="部署类型">
                <el-tag size="small">{{ deployTypeText('docker') }}</el-tag>
              </el-descriptions-item>
              <el-descriptions-item v-if="analysisResult.java_version" label="JDK 版本">
                <el-tag type="success" size="small">{{ analysisResult.java_version }}</el-tag>
              </el-descriptions-item>
              <el-descriptions-item v-if="analysisResult.node_version" label="Node.js 版本">
                <el-tag type="success" size="small">{{ analysisResult.node_version }}</el-tag>
              </el-descriptions-item>
              <el-descriptions-item v-if="analysisResult.go_version" label="Go 版本">
                <el-tag type="success" size="small">{{ analysisResult.go_version }}</el-tag>
              </el-descriptions-item>
              <el-descriptions-item v-if="analysisResult.build_requirements?.maven_version" label="Maven 插件版本">
                <el-tag :type="isMavenPluginOld ? 'warning' : 'success'" size="small">
                  {{ analysisResult.build_requirements.maven_version }}
                </el-tag>
              </el-descriptions-item>
            </el-descriptions>

            <div v-if="analysisResult.summary" class="analysis-summary">
              <el-icon><InfoFilled /></el-icon>
              <span style="white-space: pre-line">{{ analysisResult.summary }}</span>
            </div>

            <div v-if="hasPotentialIssues" class="potential-issues">
              <div class="section-title" style="color: #e6a23c">
                <el-icon><WarningFilled /></el-icon>
                <span>潜在问题（{{ analysisResult.potential_issues.length }}）</span>
              </div>
              <el-alert
                v-for="(issue, idx) in analysisResult.potential_issues"
                :key="idx"
                :title="issue"
                type="warning"
                :closable="false"
                show-icon
                style="margin-bottom: 8px"
              />
            </div>

            <div class="build-env-config">
              <div class="section-title">⚙️ 构建环境配置</div>
              <el-form :model="envConfig" label-width="140px" style="margin-top: 12px">
                <el-row :gutter="16">
                  <el-col v-if="analysisResult.language === 'java'" :span="12">
                    <el-form-item label="JDK 版本">
                      <el-select v-model="envConfig.jdk_version" size="small" style="width: 100%">
                        <el-option label="JDK 8" value="8" />
                        <el-option label="JDK 11" value="11" />
                        <el-option label="JDK 17" value="17" />
                        <el-option label="JDK 21" value="21" />
                      </el-select>
                    </el-form-item>
                  </el-col>
                  <el-col v-if="analysisResult.language === 'javascript' || analysisResult.language === 'typescript'" :span="12">
                    <el-form-item label="Node.js 版本">
                      <el-select v-model="envConfig.node_version" size="small" style="width: 100%">
                        <el-option label="Node.js 14" value="14" />
                        <el-option label="Node.js 16" value="16" />
                        <el-option label="Node.js 18" value="18" />
                        <el-option label="Node.js 20" value="20" />
                        <el-option label="Node.js 22" value="22" />
                      </el-select>
                    </el-form-item>
                  </el-col>
                  <el-col v-if="analysisResult.language === 'go'" :span="12">
                    <el-form-item label="Go 版本">
                      <el-select v-model="envConfig.go_version" size="small" style="width: 100%">
                        <el-option label="Go 1.18" value="1.18" />
                        <el-option label="Go 1.19" value="1.19" />
                        <el-option label="Go 1.20" value="1.20" />
                        <el-option label="Go 1.21" value="1.21" />
                        <el-option label="Go 1.22" value="1.22" />
                      </el-select>
                    </el-form-item>
                  </el-col>
                  <el-col v-if="analysisResult.language === 'java' && analysisResult.java_version && Number(analysisResult.java_version) >= 16" :span="12">
                    <el-form-item label="JVM 参数">
                      <el-switch v-model="envConfig.add_jvm_opts" />
                      <span class="switch-label">自动添加 --add-opens 参数</span>
                    </el-form-item>
                  </el-col>
                </el-row>
              </el-form>
            </div>

            <div v-if="analysisResult.image_recommendations && analysisResult.image_recommendations.length > 0" class="docker-section">
              <div class="section-title">🐳 Docker 镜像推荐</div>

              <div v-if="analysisResult.docker_environment && !analysisResult.docker_environment.available" class="docker-unavailable">
                <el-alert title="Docker 未安装或未运行" type="warning" :closable="false" show-icon>
                  <template #default>
                    <p>建议安装 Docker 以获得更好的构建环境隔离和版本匹配。</p>
                    <p>安装后可自动使用正确的 JDK/Node/Go 版本构建项目。</p>
                  </template>
                </el-alert>
              </div>

              <div v-else class="image-recommendations">
                <div v-for="(rec, idx) in analysisResult.image_recommendations.slice(0, 4)" :key="idx" class="image-rec-card" :class="{ 'image-available': rec.available, 'image-need-pull': rec.need_pull }">
                  <div class="image-rec-header">
                    <span class="image-name">{{ rec.full_image }}</span>
                    <el-tag v-if="rec.available" type="success" size="small">✅ 本地可用</el-tag>
                    <el-tag v-else type="warning" size="small">⬇️ 需要拉取</el-tag>
                    <el-tag v-if="idx === 0" type="danger" size="small">推荐</el-tag>
                  </div>
                  <div class="image-rec-reason">{{ rec.match_reason }}</div>
                  <div v-if="rec.need_pull" class="image-rec-pull">
                    <code>{{ rec.pull_command }}</code>
                    <el-button type="primary" size="small" :loading="pullingImage === rec.full_image" @click="pullImage(rec)">
                      拉取
                    </el-button>
                  </div>
                </div>
              </div>
            </div>

            <div v-if="analysisResult.dockerfile || analysisResult.docker_compose" class="analysis-tags">
              <el-tag v-if="analysisResult.dockerfile" type="success" size="small">
                📦 包含 Dockerfile
              </el-tag>
              <el-tag v-if="analysisResult.docker_compose" type="success" size="small">
                📦 包含 docker-compose
              </el-tag>
            </div>

            <div v-if="analysisResult.build_commands && analysisResult.build_commands.length > 0" class="build-commands">
              <div class="section-title">
                🔨 构建命令
                <el-button type="primary" size="small" text @click="showBuildCommandEdit = true">
                  编辑
                </el-button>
              </div>
              <div v-for="(cmd, idx) in analysisResult.build_commands" :key="idx" class="command-item">
                <span class="cmd-num">#{{ idx + 1 }}</span>
                <code>{{ cmd }}</code>
              </div>
            </div>

            <div v-if="analysisResult.sub_projects && analysisResult.sub_projects.length > 0" class="sub-projects">
              <div class="section-title">子项目 / 模块</div>
              <div v-for="sub in analysisResult.sub_projects" :key="sub.name" class="sub-project-item">
                <el-tag size="small" :type="projectTypeTag(sub.project_type)">{{ projectTypeText(sub.project_type) }}</el-tag>
                <span class="sub-name">{{ sub.name }}</span>
                <span class="sub-lang">{{ sub.language }}</span>
                <span v-if="sub.framework" class="sub-fw">{{ sub.framework }}</span>
              </div>
            </div>

            <el-dialog v-model="showBuildCommandEdit" title="编辑构建命令" width="600px">
              <div class="command-editor">
                <div v-for="(cmd, idx) in analysisResult.build_commands" :key="idx" class="command-edit-item">
                  <span class="cmd-num">#{{ idx + 1 }}</span>
                  <el-input v-model="analysisResult.build_commands[idx]" type="textarea" :rows="2" class="cmd-textarea" />
                  <el-button type="danger" :icon="Delete" size="small" circle @click="analysisResult.build_commands.splice(idx, 1)" />
                </div>
                <el-button type="primary" size="small" plain @click="analysisResult.build_commands.push('')">
                  + 添加命令
                </el-button>
              </div>
              <template #footer>
                <el-button @click="showBuildCommandEdit = false">取消</el-button>
                <el-button type="primary" @click="showBuildCommandEdit = false">确认</el-button>
              </template>
            </el-dialog>
          </div>
        </div>

        <div v-if="currentStep === 2" class="step-2">
          <div v-if="generatingPlan" class="loading-state">
            <el-icon class="is-loading" :size="48"><Loading /></el-icon>
            <h4>🤖 AI 正在生成部署方案...</h4>
            <p class="tip">根据代码分析结果，AI 正在为您定制最佳部署方案</p>
          </div>

          <div v-else-if="deployPlan" class="deploy-plan">
            <div class="plan-header">
              <h4>📝 部署方案</h4>
              <el-tag :type="deployPlan.source === 'ai' ? 'success' : 'info'" size="small">
                {{ deployPlan.source === 'ai' ? '🤖 AI 生成' : '📋 规则推荐' }}
              </el-tag>
            </div>

            <div v-if="deployPlan.plan.explanation" class="plan-explanation">
              <el-icon><ChatDotRound /></el-icon>
              <span>{{ deployPlan.plan.explanation }}</span>
            </div>

            <el-descriptions :column="2" border style="margin-top: 16px">
              <el-descriptions-item label="项目名称">
                <el-input v-model="deployPlan.plan.project_name" size="small" style="width: 180px" />
              </el-descriptions-item>
              <el-descriptions-item label="项目类型">
                <el-select v-model="deployPlan.plan.project_type" size="small" style="width: 140px">
                  <el-option label="前端项目" value="frontend" />
                  <el-option label="后端项目" value="backend" />
                  <el-option label="全栈项目" value="fullstack" />
                  <el-option label="静态网站" value="static" />
                </el-select>
              </el-descriptions-item>
              <el-descriptions-item label="编程语言">{{ deployPlan.plan.language }}</el-descriptions-item>
              <el-descriptions-item label="框架">{{ deployPlan.plan.framework || '-' }}</el-descriptions-item>
              <el-descriptions-item label="构建工具">{{ deployPlan.plan.build_tool }}</el-descriptions-item>
              <el-descriptions-item label="部署方式">
                <el-select v-model="deployPlan.plan.deploy_type" size="small" style="width: 140px">
                  <el-option label="Docker" value="docker" />
                  <el-option label="SSH 集群" value="ssh" />
                  <el-option label="K8s" value="k8s" />
                </el-select>
              </el-descriptions-item>
            </el-descriptions>

            <div v-if="deployPlan.plan.build_stage && deployPlan.plan.build_stage.commands && deployPlan.plan.build_stage.commands.length > 0" class="plan-stage">
              <div class="section-title">🔨 构建阶段</div>
              <div v-for="(cmd, idx) in deployPlan.plan.build_stage.commands" :key="idx" class="command-item">
                <span class="cmd-num">#{{ idx + 1 }}</span>
                <el-input v-model="deployPlan.plan.build_stage.commands[idx]" size="small" class="cmd-input" />
                <el-button type="danger" :icon="Delete" size="small" circle @click="deployPlan.plan.build_stage.commands.splice(idx, 1)" />
              </div>
              <el-button type="primary" size="small" plain @click="deployPlan.plan.build_stage.commands.push('')">
                + 添加命令
              </el-button>
            </div>

            <div v-if="deployPlan.plan.warnings && deployPlan.plan.warnings.length > 0" class="plan-warnings">
              <div class="section-title" style="color: #e6a23c">⚠️ 注意事项</div>
              <el-alert v-for="(w, idx) in deployPlan.plan.warnings" :key="idx" :title="w" type="warning" :closable="false" show-icon style="margin-bottom: 8px" />
            </div>

            <div v-if="deployPlan.plan.suggestions && deployPlan.plan.suggestions.length > 0" class="plan-suggestions">
              <div class="section-title" style="color: #409eff">💡 优化建议</div>
              <el-alert v-for="(s, idx) in deployPlan.plan.suggestions" :key="idx" :title="s" type="info" :closable="false" show-icon style="margin-bottom: 8px" />
            </div>
          </div>
        </div>

        <div v-if="currentStep === 3" class="step-3">
          <div v-if="applying" class="loading-state">
            <el-icon class="is-loading" :size="48"><Loading /></el-icon>
            <h4>🚀 正在应用部署方案...</h4>
            <p class="tip">系统正在创建项目、流水线并触发构建</p>
          </div>

          <div v-else-if="applyResult" class="apply-result">
            <el-result :icon="applySuccess ? 'success' : 'warning'" :title="applySuccess ? '部署方案已应用！' : '部分操作未完成'" :sub-title="applyResult.message">
              <template #extra>
                <div class="result-details">
                  <el-descriptions :column="1" border>
                    <el-descriptions-item label="项目名称">{{ applyResult.project?.name }}</el-descriptions-item>
                    <el-descriptions-item label="项目ID">{{ applyResult.project?.id }}</el-descriptions-item>
                    <el-descriptions-item v-if="applyResult.pipeline" label="流水线">{{ applyResult.pipeline?.name }}</el-descriptions-item>
                    <el-descriptions-item v-if="applyResult.build" label="构建ID">{{ applyResult.build?.id }}</el-descriptions-item>
                  </el-descriptions>
                </div>
                <div class="result-actions">
                  <el-button type="primary" @click="goToProject">查看项目</el-button>
                  <el-button @click="goToBuilds">查看构建</el-button>
                </div>
              </template>
            </el-result>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="dialog-footer">
        <el-button @click="visible = false">关闭</el-button>
        <el-button v-if="currentStep > 0 && !analyzing && !generatingPlan && !applying" @click="prevStep">上一步</el-button>
        <el-button v-if="currentStep === 2 && deployPlan" type="warning" :icon="Tools" @click="showErrorAnalysis = true">
          🛠️ 构建错误分析
        </el-button>
        <el-button v-if="currentStep === 0" type="primary" :loading="analyzing" :disabled="!repoForm.git_url" @click="startAnalyze">
          {{ analyzing ? '分析中...' : '🔍 开始分析' }}
        </el-button>
        <el-button v-if="currentStep === 1 && analysisResult" type="primary" @click="generatePlan">
          🤖 生成部署方案
        </el-button>
        <el-button v-if="currentStep === 2 && deployPlan" type="primary" @click="applyPlan">
          ✅ 确认并执行
        </el-button>
      </div>
    </template>

    <el-dialog v-model="showErrorAnalysis" title="🛠️ 构建错误分析" width="700px" destroy-on-close>
      <div class="error-analysis">
        <p class="tip">粘贴构建错误日志，系统会自动分析原因并给出修复方案</p>
        <el-input v-model="errorLogs" type="textarea" :rows="8" placeholder="粘贴构建错误日志内容..." />
        <div class="analysis-actions">
          <el-button type="primary" :loading="analyzingErrorLogs" @click="analyzeBuildError">
            🔍 开始分析
          </el-button>
        </div>
        <div v-if="errorAnalysisResult" class="analysis-result">
          <div class="section-title">📋 分析结果</div>
          <div class="analysis-content" v-html="formatAnalysisResult(errorAnalysisResult)"></div>
        </div>
      </div>
    </el-dialog>
  </el-dialog>
</template>

<script setup>
import { ref, reactive, computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Link, Loading, CircleCheck, InfoFilled, ChatDotRound, Delete, WarningFilled, Tools } from '@element-plus/icons-vue'
import { deployHelperAPI } from '../../api'

const emit = defineEmits(['success', 'close'])
const router = useRouter()

const visible = ref(false)
const currentStep = ref(0)
const analyzing = ref(false)
const generatingPlan = ref(false)
const applying = ref(false)
const analyzingError = ref(false)
const analyzeProgress = ref(0)
const analysisResult = ref(null)
const deployPlan = ref(null)
const applyResult = ref(null)
const applySuccess = ref(false)
const showBuildCommandEdit = ref(false)
const showErrorAnalysis = ref(false)
const errorLogs = ref('')
const analyzingErrorLogs = ref(false)
const errorAnalysisResult = ref('')
const pullingImage = ref('')

const repoForm = reactive({
  git_url: '',
  git_branch: 'main',
  git_auth_type: 'none',
  git_username: '',
  git_password: '',
  git_key_path: '',
  description: ''
})

const envConfig = reactive({
  jdk_version: '',
  node_version: '',
  go_version: '',
  add_jvm_opts: true
})

const hasPotentialIssues = computed(() => {
  return analysisResult.value?.potential_issues?.length > 0
})

const isMavenPluginOld = computed(() => {
  const ver = analysisResult.value?.build_requirements?.maven_version
  if (!ver) return false
  const parts = ver.split('.')
  const major = parseInt(parts[0] || '0')
  const minor = parseInt(parts[1] || '0')
  if (major < 3) return true
  if (major === 3 && minor < 8) return true
  return false
})

const compareVersions = (v1, v2) => {
  const p1 = v1.replace(/^1\./, '').split('.').map(Number)
  const p2 = v2.replace(/^1\./, '').split('.').map(Number)
  for (let i = 0; i < Math.max(p1.length, p2.length); i++) {
    const n1 = p1[i] || 0
    const n2 = p2[i] || 0
    if (n1 > n2) return 1
    if (n1 < n2) return -1
  }
  return 0
}

watch(() => analysisResult.value, (val) => {
  if (val) {
    if (val.build_requirements?.jdk_version) {
      envConfig.jdk_version = val.build_requirements.jdk_version
    } else if (val.java_version) {
      envConfig.jdk_version = val.java_version
    }
    if (val.build_requirements?.node_version) {
      envConfig.node_version = val.build_requirements.node_version
    } else if (val.node_version) {
      envConfig.node_version = val.node_version
    }
    if (val.build_requirements?.go_version) {
      envConfig.go_version = val.build_requirements.go_version
    } else if (val.go_version) {
      envConfig.go_version = val.go_version
    }
  }
})

const projectTypeText = (type) => {
  const map = { frontend: '前端项目', backend: '后端项目', fullstack: '全栈项目', static: '静态网站' }
  return map[type] || type || '未知'
}

const projectTypeTag = (type) => {
  const map = { frontend: 'success', backend: 'primary', fullstack: 'warning', static: 'info' }
  return map[type] || 'info'
}

const deployTypeText = (type) => {
  const map = { docker: 'Docker', ssh: 'SSH集群', k8s: 'Kubernetes' }
  return map[type] || type
}

const open = () => {
  visible.value = true
  currentStep.value = 0
  analysisResult.value = null
  deployPlan.value = null
  applyResult.value = null
  analyzingError.value = false
  Object.assign(repoForm, {
    git_url: '', git_branch: 'main', git_auth_type: 'none',
    git_username: '', git_password: '', git_key_path: '', description: ''
  })
  Object.assign(envConfig, {
    jdk_version: '', node_version: '', go_version: '', add_jvm_opts: true
  })
}

const startAnalyze = async () => {
  if (!repoForm.git_url) {
    ElMessage.warning('请输入仓库地址')
    return
  }

  analyzing.value = true
  currentStep.value = 1
  analyzeProgress.value = 0

  const progressTimer = setInterval(() => {
    if (analyzeProgress.value < 3) {
      analyzeProgress.value++
    }
  }, 3000)

  try {
    const res = await deployHelperAPI.analyzeRepo({
      git_url: repoForm.git_url,
      git_branch: repoForm.git_branch,
      git_auth_type: repoForm.git_auth_type,
      git_username: repoForm.git_username,
      git_password: repoForm.git_password,
      git_key_path: repoForm.git_key_path
    })
    analysisResult.value = res
    analyzeProgress.value = 4
    ElMessage.success('代码分析完成！')
  } catch (e) {
    ElMessage.error('代码分析失败: ' + (e.message || '请检查仓库地址和认证信息'))
    currentStep.value = 0
  } finally {
    clearInterval(progressTimer)
    analyzing.value = false
  }
}

const adjustBuildCommandsByEnvConfig = () => {
  if (!analysisResult.value) return
}

const pullImage = async (rec) => {
  pullingImage.value = rec.full_image
  try {
    await deployHelperAPI.pullDockerImage({ image: rec.full_image })
    ElMessage.success(`镜像 ${rec.full_image} 拉取成功！`)
    rec.available = true
    rec.need_pull = false
  } catch (e) {
    ElMessage.error('拉取镜像失败: ' + (e.message || '请检查 Docker 是否运行'))
  } finally {
    pullingImage.value = ''
  }
}

const generatePlan = async () => {

  generatingPlan.value = true
  currentStep.value = 2

  try {
    const res = await deployHelperAPI.generateDeployPlan({
      analysis: analysisResult.value,
      description: repoForm.description
    })
    deployPlan.value = res
    ElMessage.success('部署方案生成完成！')
  } catch (e) {
    ElMessage.error('方案生成失败: ' + (e.message || '请重试'))
    currentStep.value = 1
  } finally {
    generatingPlan.value = false
  }
}

const applyPlan = async () => {
  applying.value = true
  currentStep.value = 3

  try {
    const res = await deployHelperAPI.applyDeployPlan({
      plan: deployPlan.value.plan,
      analysis: analysisResult.value,
      git_url: repoForm.git_url,
      git_branch: repoForm.git_branch,
      git_auth_type: repoForm.git_auth_type,
      git_username: repoForm.git_username,
      git_password: repoForm.git_password,
      git_key_path: repoForm.git_key_path,
      env_config: {
        jdk_version: envConfig.jdk_version,
        node_version: envConfig.node_version,
        go_version: envConfig.go_version,
        add_jvm_opts: envConfig.add_jvm_opts
      }
    })
    applyResult.value = res
    applySuccess.value = !!res.build
    ElMessage.success(res.message || '部署方案已应用！')
    emit('success')
  } catch (e) {
    ElMessage.error('方案应用失败: ' + (e.message || '请重试'))
    currentStep.value = 2
  } finally {
    applying.value = false
  }
}

const prevStep = () => {
  if (currentStep.value > 0) {
    currentStep.value--
  }
}

const goToProject = () => {
  if (applyResult.value?.project?.id) {
    router.push(`/projects/${applyResult.value.project.id}`)
  } else {
    router.push('/projects')
  }
  visible.value = false
}

const goToBuilds = () => {
  router.push('/builds')
  visible.value = false
}

const analyzeBuildError = async () => {
  if (!errorLogs.value.trim()) {
    ElMessage.warning('请输入构建错误日志')
    return
  }

  analyzingErrorLogs.value = true
  try {
    const res = await deployHelperAPI.analyzeBuildError({
      logs: errorLogs.value,
      analysis: analysisResult.value
    })
    errorAnalysisResult.value = res.analysis
    ElMessage.success('分析完成！')
  } catch (e) {
    ElMessage.error('分析失败: ' + (e.message || '请重试'))
  } finally {
    analyzingErrorLogs.value = false
  }
}

const formatAnalysisResult = (text) => {
  if (!text) return ''
  return text
    .replace(/\n/g, '<br>')
    .replace(/方案 \d+：/g, '<strong style="color: #409eff;">$&</strong>')
    .replace(/❌/g, '<span style="color: #f56c6c;">❌</span>')
    .replace(/✅/g, '<span style="color: #67c23a;">✅</span>')
    .replace(/🔍/g, '<span style="color: #409eff;">🔍</span>')
    .replace(/🛠️/g, '<span style="color: #e6a23c;">🛠️</span>')
    .replace(/⚠️/g, '<span style="color: #e6a23c;">⚠️</span>')
    .replace(/💡/g, '<span style="color: #409eff;">💡</span>')
    .replace(/📋/g, '<span style="color: #409eff;">📋</span>')
    .replace(/🤖/g, '<span style="color: #67c23a;">🤖</span>')
}

const handleClose = () => {
  currentStep.value = 0
  analysisResult.value = null
  deployPlan.value = null
  applyResult.value = null
  errorAnalysisResult.value = ''
  errorLogs.value = ''
  emit('close')
}

defineExpose({ open })
</script>

<style scoped>
.smart-deploy-container {
  padding: 20px 0;
}

.step-content {
  margin-top: 30px;
  min-height: 400px;
}

.step-content h4 {
  margin: 0 0 10px 0;
  color: #303133;
  font-size: 16px;
}

.tip {
  color: #909399;
  margin-bottom: 16px;
  font-size: 14px;
}

.form-tip {
  color: #909399;
  font-size: 12px;
  margin-top: 5px;
}

.loading-state {
  text-align: center;
  padding: 60px 20px;
}

.loading-state h4 {
  margin-top: 16px;
  color: #303133;
}

.loading-steps {
  display: flex;
  justify-content: center;
  gap: 40px;
  margin-top: 30px;
}

.loading-step {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #c0c4cc;
  font-size: 14px;
  transition: color 0.3s;
}

.loading-step.active {
  color: #409eff;
}

.loading-step.done {
  color: #67c23a;
}

.step-num {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: #e4e7ed;
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
}

.result-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.analysis-summary {
  margin-top: 16px;
  padding: 12px;
  background: #f0f9eb;
  border-radius: 6px;
  border-left: 3px solid #67c23a;
  color: #606266;
  font-size: 14px;
  line-height: 1.6;
  display: flex;
  gap: 8px;
  align-items: flex-start;
}

.analysis-summary .el-icon {
  flex-shrink: 0;
  margin-top: 3px;
}

.analysis-tags {
  margin-top: 12px;
  display: flex;
  gap: 8px;
}

.section-title {
  font-weight: 600;
  color: #303133;
  margin: 16px 0 10px;
  font-size: 14px;
}

.build-commands,
.plan-stage {
  margin-top: 12px;
}

.command-item {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
}

.cmd-num {
  color: #909399;
  font-size: 12px;
  width: 24px;
  flex-shrink: 0;
}

.command-item code {
  background: #f5f7fa;
  padding: 6px 12px;
  border-radius: 4px;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 13px;
  color: #303133;
  flex: 1;
}

.cmd-input {
  flex: 1;
  font-family: 'Consolas', 'Monaco', monospace;
}

.sub-projects {
  margin-top: 12px;
}

.sub-project-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  background: #f5f7fa;
  border-radius: 4px;
  margin-bottom: 6px;
}

.sub-name {
  font-weight: 500;
  color: #303133;
}

.sub-lang {
  color: #909399;
  font-size: 13px;
}

.sub-fw {
  color: #409eff;
  font-size: 13px;
}

.plan-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.plan-explanation {
  margin-top: 16px;
  padding: 14px;
  background: linear-gradient(135deg, #667eea11, #764ba211);
  border-radius: 8px;
  border-left: 3px solid #667eea;
  color: #606266;
  font-size: 14px;
  line-height: 1.8;
  display: flex;
  gap: 10px;
  align-items: flex-start;
}

.plan-explanation .el-icon {
  flex-shrink: 0;
  margin-top: 4px;
  color: #667eea;
}

.plan-warnings,
.plan-suggestions {
  margin-top: 12px;
}

.result-details {
  margin-bottom: 16px;
}

.result-actions {
  display: flex;
  justify-content: center;
  gap: 12px;
}

.dialog-footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

:deep(.el-descriptions__label) {
  width: 100px;
}

.result-header .header-tags {
  display: flex;
  gap: 8px;
}

.potential-issues {
  margin-top: 16px;
}

.potential-issues .section-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.build-env-config {
  margin-top: 16px;
  padding: 16px;
  background: #f8f9fa;
  border-radius: 8px;
}

.switch-label {
  margin-left: 8px;
  color: #606266;
  font-size: 13px;
}

.command-editor {
  max-height: 400px;
  overflow-y: auto;
}

.command-edit-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-bottom: 10px;
}

.cmd-textarea {
  flex: 1;
  font-family: 'Consolas', 'Monaco', monospace;
}

.error-analysis {
  padding: 10px 0;
}

.error-analysis .tip {
  color: #909399;
  margin-bottom: 12px;
  font-size: 13px;
}

.error-analysis .analysis-actions {
  margin: 16px 0;
  text-align: right;
}

.error-analysis .analysis-content {
  padding: 16px;
  background: #f5f7fa;
  border-radius: 6px;
  line-height: 1.8;
  font-size: 14px;
  color: #303133;
  white-space: pre-wrap;
}

.docker-section {
  margin-top: 16px;
}

.docker-unavailable {
  margin-bottom: 12px;
}

.image-recommendations {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.image-rec-card {
  padding: 12px 16px;
  border-radius: 8px;
  border: 1px solid #e4e7ed;
  transition: border-color 0.3s;
}

.image-rec-card.image-available {
  border-color: #67c23a;
  background: linear-gradient(135deg, #f0f9eb22, #e1f3d822);
}

.image-rec-card.image-need-pull {
  border-color: #e6a23c;
  background: linear-gradient(135deg, #fdf6ec22, #faecd822);
}

.image-rec-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.image-name {
  font-family: 'Consolas', 'Monaco', monospace;
  font-weight: 600;
  color: #303133;
  font-size: 14px;
}

.image-rec-reason {
  color: #606266;
  font-size: 13px;
  margin-bottom: 6px;
}

.image-rec-pull {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 6px;
}

.image-rec-pull code {
  background: #f5f7fa;
  padding: 4px 8px;
  border-radius: 4px;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 12px;
  color: #606266;
}
</style>
