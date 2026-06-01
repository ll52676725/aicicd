<!--
  @file 项目列表页面 ProjectList.vue
  @description CI/CD 平台的项目管理页面，提供项目列表展示、搜索筛选、
               新建/编辑/删除项目、触发构建等功能。
               部署配置支持结构化表单：根据部署方式动态展示对应的服务器选择和配置字段。
-->
<template>
  <div class="page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>项目管理</span>
          <div class="header-actions">
            <el-input v-model="keyword" placeholder="搜索项目名称" style="width: 220px; margin-right: 12px" clearable @input="loadData" />
            <el-select v-model="typeFilter" placeholder="项目类型" clearable style="width: 140px; margin-right: 12px" @change="loadData">
              <el-option label="前端" value="frontend" />
              <el-option label="后端" value="backend" />
              <el-option label="全栈" value="fullstack" />
            </el-select>
            <el-button type="success" @click="smartDeployRef?.open()">
              🧠 智能部署
            </el-button>
            <el-button type="primary" @click="openCreateDialog">
              <el-icon><Plus /></el-icon>
              新建项目
            </el-button>
          </div>
        </div>
      </template>

      <el-table :data="list" style="width: 100%" v-loading="loading">
        <el-table-column prop="name" label="项目名称" min-width="140" />
        <el-table-column prop="description" label="描述" min-width="200" />
        <el-table-column prop="type" label="项目类型" width="100">
          <template #default="{ row }">
            <el-tag :type="typeColor(row.type)" size="small">{{ typeText(row.type) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="deploy_type" label="部署方式" width="100">
          <template #default="{ row }">
            <el-tag size="small">{{ deployTypeText(row.deploy_type) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="git_branch" label="分支" width="100" />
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
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button type="primary" link @click="viewDetail(row)">详情</el-button>
            <el-button type="success" link @click="triggerBuild(row)">构建</el-button>
            <el-button type="warning" link @click="editProject(row)">编辑</el-button>
            <el-button type="danger" link @click="deleteProject(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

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

    <!-- 新建/编辑项目对话框 - 结构化部署配置 -->
    <el-dialog v-model="showCreateDialog" :title="isEdit ? '编辑项目' : '新建项目'" width="750px" destroy-on-close>
      <el-form :model="projectForm" :rules="projectRules" ref="projectFormRef" label-width="100px">
        <!-- 基本信息区域 -->
        <el-divider content-position="left">基本信息</el-divider>
        <el-form-item label="项目名称" prop="name">
          <el-input v-model="projectForm.name" placeholder="请输入项目名称" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="projectForm.description" type="textarea" :rows="2" placeholder="项目描述" />
        </el-form-item>
        <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="项目类型" prop="type">
              <el-select v-model="projectForm.type" style="width: 100%">
                <el-option label="前端项目" value="frontend" />
                <el-option label="后端项目" value="backend" />
                <el-option label="全栈项目" value="fullstack" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="默认分支">
              <el-input v-model="projectForm.git_branch" placeholder="main" />
            </el-form-item>
          </el-col>
        </el-row>

        <!-- Git 配置区域 -->
        <el-divider content-position="left">Git 仓库配置</el-divider>
        <el-form-item label="Git地址" prop="git_url">
          <el-input v-model="projectForm.git_url" placeholder="https://github.com/xxx/xxx.git" />
        </el-form-item>
        <el-row :gutter="20">
          <el-col :span="12">
            <el-form-item label="认证方式">
              <el-select v-model="projectForm.git_auth_type" style="width: 100%">
                <el-option label="无需认证" value="none" />
                <el-option label="用户名密码" value="password" />
                <el-option label="SSH密钥" value="ssh_key" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12" v-if="projectForm.git_auth_type === 'password'">
            <el-form-item label="用户名">
              <el-input v-model="projectForm.git_username" placeholder="Git 用户名" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="20" v-if="projectForm.git_auth_type === 'password'">
          <el-col :span="12">
            <el-form-item label="密码">
              <el-input v-model="projectForm.git_password" type="password" show-password placeholder="Git 密码或Token" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item v-if="projectForm.git_auth_type === 'ssh_key'" label="SSH私钥">
          <el-input v-model="projectForm.git_key_path" placeholder="私钥文件路径，如 ~/.ssh/id_rsa" />
        </el-form-item>

        <!-- 部署配置区域 - 根据部署方式动态展示 -->
        <el-divider content-position="left">部署配置</el-divider>
        <el-form-item label="部署方式" prop="deploy_type">
          <el-radio-group v-model="projectForm.deploy_type" @change="onDeployTypeChange">
            <el-radio-button value="ssh">SSH 集群</el-radio-button>
            <el-radio-button value="docker">Docker</el-radio-button>
            <el-radio-button value="k8s">Kubernetes</el-radio-button>
          </el-radio-group>
        </el-form-item>

        <!-- ========== SSH 部署配置 ========== -->
        <template v-if="projectForm.deploy_type === 'ssh'">
          <el-form-item label="目标服务器" prop="ssh_server_ids">
            <el-select
              v-model="sshForm.server_ids"
              multiple
              filterable
              placeholder="选择要部署到的服务器"
              style="width: 100%"
            >
              <el-option
                v-for="srv in sshServers"
                :key="srv.id"
                :label="`${srv.name} (${srv.host}:${srv.port})`"
                :value="srv.id"
              />
            </el-select>
            <div style="margin-top: 4px; font-size: 12px; color: #909399">
              如需添加新服务器，请前往「服务器管理」页面
            </div>
          </el-form-item>
          <el-form-item label="认证信息">
            <el-radio-group v-model="sshForm.auth_mode" @change="onSSHAuthModeChange">
              <el-radio value="inherit">使用服务器凭据</el-radio>
              <el-radio value="custom">自定义凭据</el-radio>
            </el-radio-group>
          </el-form-item>
          <template v-if="sshForm.auth_mode === 'custom'">
            <el-row :gutter="20">
              <el-col :span="12">
                <el-form-item label="SSH用户名">
                  <el-input v-model="sshForm.username" placeholder="deploy" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="认证方式">
                  <el-select v-model="sshForm.auth_type" style="width: 100%">
                    <el-option label="密码" value="password" />
                    <el-option label="SSH密钥" value="key" />
                  </el-select>
                </el-form-item>
              </el-col>
            </el-row>
            <el-form-item v-if="sshForm.auth_type === 'password'" label="SSH密码">
              <el-input v-model="sshForm.password" type="password" show-password placeholder="服务器登录密码" />
            </el-form-item>
            <el-form-item v-else label="SSH私钥路径">
              <el-input v-model="sshForm.key_path" placeholder="如 /home/deploy/.ssh/id_rsa" />
            </el-form-item>
          </template>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="产物目录">
                <el-input v-model="sshForm.source" placeholder="dist（构建产物相对路径）" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="目标路径">
                <el-input v-model="sshForm.target" placeholder="/var/www/app（服务器上的路径）" />
              </el-form-item>
            </el-col>
          </el-row>
          <el-form-item label="并行部署">
            <el-switch v-model="sshForm.parallel" active-text="同时部署到所有服务器" inactive-text="逐台顺序部署" />
          </el-form-item>
          <el-form-item label="部署前命令">
            <el-input v-model="sshForm.pre_commands_text" type="textarea" :rows="2" placeholder="每行一条命令，如：systemctl stop nginx" />
          </el-form-item>
          <el-form-item label="部署后命令">
            <el-input v-model="sshForm.post_commands_text" type="textarea" :rows="2" placeholder="每行一条命令，如：systemctl start nginx" />
          </el-form-item>
        </template>

        <!-- ========== Docker 部署配置（小白友好版） ========== -->
        <template v-if="projectForm.deploy_type === 'docker'">
          <!-- 智能配置推荐 -->
          <el-card class="ai-suggestion-card" shadow="never">
            <div class="ai-header">
              <span class="ai-icon">🤖</span>
              <div>
                <div class="ai-title">智能配置助手</div>
                <div class="ai-desc">根据您的项目类型，我们已自动推荐最佳配置，您可以直接使用或简单调整</div>
              </div>
              <el-button v-if="aiEnabled" type="primary" size="small" :icon="MagicStick" :loading="aiGenerating" @click="aiGenerateDockerConfig">
                {{ aiGenerating ? '生成中...' : 'AI 智能定制' }}
              </el-button>
            </div>
            <div v-if="aiExplanation" class="ai-explanation">
              <el-icon><InfoFilled /></el-icon>
              <span v-html="aiExplanation"></span>
            </div>
          </el-card>

          <!-- 简单模式 - 只显示最必要的配置 -->
          <el-divider content-position="left">
            <span class="divider-title">
              <el-icon><Setting /></el-icon>
              基础配置
            </span>
          </el-divider>

          <el-form-item label="访问端口">
            <el-input-number v-model="dockerSimpleForm.port" :min="1" :max="65535" style="width: 100%" />
          </el-form-item>

          <el-form-item label="应用名称">
            <el-input v-model="dockerSimpleForm.app_name" placeholder="比如：my-website" />
          </el-form-item>

          <el-form-item label="自动重启">
            <el-switch v-model="dockerSimpleForm.auto_restart" active-text="开启" inactive-text="关闭" />
          </el-form-item>

          <!-- 帮助提示（可折叠） -->
          <div class="help-toggle" @click="showFieldHelps = !showFieldHelps">
            <el-icon class="help-icon"><InfoFilled /></el-icon>
            <span>{{ showFieldHelps ? '收起帮助' : '💡 这些字段是什么意思？' }}</span>
            <el-icon class="arrow-icon">{{ showFieldHelps ? '↑' : '↓' }}</el-icon>
          </div>

          <div v-show="showFieldHelps" class="field-helps-panel">
            <div class="help-item">
              <span class="help-label">访问端口：</span>
              <span class="help-text">您在浏览器访问网站时输入的端口号，比如 <strong>8080</strong> 就是访问 http://服务器IP:8080</span>
            </div>
            <div class="help-item">
              <span class="help-label">应用名称：</span>
              <span class="help-text">给您的应用起个名字，方便管理，用英文小写字母和数字</span>
            </div>
            <div class="help-item">
              <span class="help-label">自动重启：</span>
              <span class="help-text">建议开启！这样服务器重启或应用崩溃时会自动重新启动</span>
            </div>
          </div>

          <!-- 高级模式开关 -->
          <el-divider content-position="left">
            <span class="divider-title" @click="showAdvanced = !showAdvanced" style="cursor: pointer">
              <el-icon><ArrowDown v-if="!showAdvanced" /><ArrowUp v-else /></el-icon>
              高级配置（可选，{{ showAdvanced ? '点击收起' : '点击展开' }}）
            </span>
          </el-divider>

          <div v-show="showAdvanced" class="advanced-config">
            <el-alert type="info" :closable="false" style="margin-bottom: 16px">
              <template #title>💡 提示</template>
              以下配置已根据您的项目类型自动设置好了，如果您不了解这些选项的含义，保持默认即可！
            </el-alert>

            <el-form-item label="部署模板">
              <el-select v-model="dockerSimpleForm.template_id" style="width: 100%" @change="onTemplateChange">
                <el-option
                  v-for="t in dockerTemplates"
                  :key="t.id"
                  :label="`${t.icon} ${t.name}`"
                  :value="t.id"
                >
                  <span style="margin-right: 8px">{{ t.icon }}</span>
                  <span>{{ t.name }}</span>
                  <span style="float: right; color: #909399; font-size: 12px">{{ t.description }}</span>
                </el-option>
              </el-select>
            </el-form-item>

            <el-form-item label="环境变量">
              <el-input v-model="dockerSimpleForm.env_text" type="textarea" :rows="2" placeholder="比如：DB_PASSWORD=123456，每行一个" />
            </el-form-item>

            <div class="help-toggle" @click="showAdvancedFieldHelps = !showAdvancedFieldHelps">
              <el-icon class="help-icon"><QuestionFilled /></el-icon>
              <span>{{ showAdvancedFieldHelps ? '收起帮助' : '💡 高级配置说明' }}</span>
              <el-icon class="arrow-icon">{{ showAdvancedFieldHelps ? '↑' : '↓' }}</el-icon>
            </div>

            <div v-show="showAdvancedFieldHelps" class="field-helps-panel">
              <div class="help-item">
                <span class="help-label">部署模板：</span>
                <span class="help-text">选择与您项目匹配的模板，系统会自动生成对应的 Docker 配置</span>
              </div>
              <div class="help-item">
                <span class="help-label">环境变量：</span>
                <span class="help-text">给您的应用传递一些配置信息，比如数据库密码、API密钥等</span>
              </div>
            </div>

            <el-divider content-position="left">
              <span class="divider-title">
                <el-icon><WarningFilled style="color: #e6a23c" /></el-icon>
                镜像仓库配置（仅当需要推送到远程仓库时填写）
              </span>
            </el-divider>

            <el-form-item label="仓库地址">
              <el-input v-model="dockerSimpleForm.registry" placeholder="比如：registry.cn-hangzhou.aliyuncs.com" />
            </el-form-item>

            <el-row :gutter="20">
              <el-col :span="12">
                <el-form-item label="仓库用户名">
                  <el-input v-model="dockerSimpleForm.registry_username" placeholder="您的镜像仓库用户名" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="仓库密码">
                  <el-input v-model="dockerSimpleForm.registry_password" type="password" show-password placeholder="您的镜像仓库密码" />
                </el-form-item>
              </el-col>
            </el-row>

            <div class="help-toggle" @click="showRegistryHelps = !showRegistryHelps">
              <el-icon class="help-icon"><WarningFilled /></el-icon>
              <span>{{ showRegistryHelps ? '收起说明' : '❓ 什么是镜像仓库？' }}</span>
              <el-icon class="arrow-icon">{{ showRegistryHelps ? '↑' : '↓' }}</el-icon>
            </div>

            <div v-show="showRegistryHelps" class="field-helps-panel warning">
              <div class="help-item">
                <span class="help-text">就像手机的应用商店，用来存储和分发您的应用镜像。</span>
              </div>
              <div class="help-item">
                <span class="help-text">• 如果只在这台服务器部署，<strong>不需要</strong>填写</span>
              </div>
              <div class="help-item">
                <span class="help-text">• 如果需要部署到多台服务器，才需要配置</span>
              </div>
              <div class="help-item">
                <span class="help-text">• <strong>和 Git 代码地址完全是两回事</strong>！</span>
              </div>
              <div class="help-item">
                <span class="help-text">• 常用的有：Docker Hub、阿里云镜像服务、腾讯云镜像仓库等</span>
              </div>
            </div>
          </div>
        </template>

        <!-- ========== Kubernetes 部署配置 ========== -->
        <template v-if="projectForm.deploy_type === 'k8s'">
          <el-form-item label="K8s 集群">
            <el-select v-model="k8sForm.cluster_server_id" filterable placeholder="选择 Kubernetes 集群" style="width: 100%">
              <el-option
                v-for="srv in k8sServers"
                :key="srv.id"
                :label="`${srv.name} (${srv.host}:${srv.port})`"
                :value="srv.id"
              />
            </el-select>
            <div style="margin-top: 4px; font-size: 12px; color: #909399">
              请先在「服务器管理」中添加 K8s 集群并配置 kubeconfig
            </div>
          </el-form-item>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="命名空间">
                <el-input v-model="k8sForm.namespace" placeholder="default" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="Deployment">
                <el-input v-model="k8sForm.deployment" placeholder="my-app" />
              </el-form-item>
            </el-col>
          </el-row>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="容器镜像">
                <el-input v-model="k8sForm.image" placeholder="registry.example.com/my-app" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="镜像标签">
                <el-input v-model="k8sForm.image_tag" placeholder="latest" />
              </el-form-item>
            </el-col>
          </el-row>
          <el-row :gutter="20">
            <el-col :span="8">
              <el-form-item label="副本数">
                <el-input-number v-model="k8sForm.replicas" :min="1" :max="100" />
              </el-form-item>
            </el-col>
            <el-col :span="8">
              <el-form-item label="容器端口">
                <el-input-number v-model="k8sForm.container_port" :min="1" :max="65535" />
              </el-form-item>
            </el-col>
            <el-col :span="8">
              <el-form-item label="更新策略">
                <el-select v-model="k8sForm.strategy" style="width: 100%">
                  <el-option label="滚动更新" value="RollingUpdate" />
                  <el-option label="重建" value="Recreate" />
                </el-select>
              </el-form-item>
            </el-col>
          </el-row>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="最大激增">
                <el-input v-model="k8sForm.max_surge" placeholder="25%" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="最大不可用">
                <el-input v-model="k8sForm.max_unavailable" placeholder="25%" />
              </el-form-item>
            </el-col>
          </el-row>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="CPU 请求">
                <el-input v-model="k8sForm.cpu_request" placeholder="500m" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="内存请求">
                <el-input v-model="k8sForm.memory_request" placeholder="512Mi" />
              </el-form-item>
            </el-col>
          </el-row>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="CPU 限制">
                <el-input v-model="k8sForm.cpu_limit" placeholder="2" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="内存限制">
                <el-input v-model="k8sForm.memory_limit" placeholder="1Gi" />
              </el-form-item>
            </el-col>
          </el-row>
          <el-form-item label="环境变量">
            <el-input v-model="k8sForm.env_text" type="textarea" :rows="2" placeholder="KEY=VALUE，每行一个" />
          </el-form-item>
          <el-row :gutter="20">
            <el-col :span="12">
              <el-form-item label="Service类型">
                <el-select v-model="k8sForm.service_type" style="width: 100%">
                  <el-option label="ClusterIP" value="ClusterIP" />
                  <el-option label="NodePort" value="NodePort" />
                  <el-option label="LoadBalancer" value="LoadBalancer" />
                </el-select>
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item label="Service端口">
                <el-input-number v-model="k8sForm.service_port" :min="1" :max="65535" />
              </el-form-item>
            </el-col>
          </el-row>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="showCreateDialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveProject">确定</el-button>
      </template>
    </el-dialog>

    <SmartDeploy ref="smartDeployRef" @success="loadData" />
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Delete, MagicStick, InfoFilled, Setting, ArrowDown, ArrowUp,
  QuestionFilled, WarningFilled
} from '@element-plus/icons-vue'
import { projectAPI, buildAPI, serverAPI, deployHelperAPI } from '../api'
import SmartDeploy from './components/SmartDeploy.vue'

const router = useRouter()
const smartDeployRef = ref(null)
const list = ref([])
const loading = ref(false)
const total = ref(0)
const page = ref(1)
const size = ref(10)
const keyword = ref('')
const typeFilter = ref('')

const showCreateDialog = ref(false)
const isEdit = ref(false)
const editId = ref(null)
const saving = ref(false)
const projectFormRef = ref()

// 服务器列表（按类型缓存）
const sshServers = ref([])
const dockerServers = ref([])
const k8sServers = ref([])

// Docker 部署简化表单
const dockerSimpleForm = reactive({
  port: 8080,
  app_name: '',
  auto_restart: true,
  template_id: '',
  env_text: '',
  registry: '',
  registry_username: '',
  registry_password: ''
})

// Docker 模板列表
const dockerTemplates = ref([])

// UI 状态
const showAdvanced = ref(false)
const aiEnabled = ref(false)
const aiGenerating = ref(false)
const aiExplanation = ref('')

// 项目基础表单
const projectForm = reactive({
  name: '',
  description: '',
  type: 'frontend',
  git_url: '',
  git_branch: 'main',
  git_auth_type: 'none',
  git_username: '',
  git_password: '',
  git_key_path: '',
  deploy_type: 'ssh',
  deploy_config: '',
  env_vars: ''
})

// SSH 部署配置表单
const sshForm = reactive({
  server_ids: [],
  auth_mode: 'inherit',
  auth_type: 'password',
  username: '',
  password: '',
  key_path: '',
  source: '',
  target: '',
  parallel: true,
  pre_commands_text: '',
  post_commands_text: ''
})

// Docker 部署配置表单
const dockerForm = reactive({
  registry_server_id: null,
  image_name: '',
  image_tag: 'latest',
  dockerfile: 'Dockerfile',
  context: '.',
  registry: '',
  registry_username: '',
  registry_password: '',
  ports: [{ host: '', container: '' }],
  env_text: '',
  restart_policy: 'unless-stopped'
})

// K8s 部署配置表单
const k8sForm = reactive({
  cluster_server_id: null,
  namespace: 'default',
  deployment: '',
  image: '',
  image_tag: 'latest',
  replicas: 2,
  container_port: 8080,
  strategy: 'RollingUpdate',
  max_surge: '25%',
  max_unavailable: '25%',
  cpu_request: '',
  memory_request: '',
  cpu_limit: '',
  memory_limit: '',
  env_text: '',
  service_type: 'ClusterIP',
  service_port: 80
})

const projectRules = {
  name: [{ required: true, message: '请输入项目名称', trigger: 'blur' }],
  type: [{ required: true, message: '请选择项目类型', trigger: 'change' }],
  git_url: [{ required: true, message: '请输入Git地址', trigger: 'blur' }],
  deploy_type: [{ required: true, message: '请选择部署方式', trigger: 'change' }]
}

// UI 状态 - 帮助提示展开状态
const showFieldHelps = ref(false)
const showAdvancedFieldHelps = ref(false)
const showRegistryHelps = ref(false)

/**
 * 加载项目列表数据
 */
const loadData = async () => {
  loading.value = true
  try {
    const params = { page: page.value, size: size.value }
    if (keyword.value) params.keyword = keyword.value
    if (typeFilter.value) params.type = typeFilter.value
    const result = await projectAPI.list(params)
    list.value = result.list
    total.value = result.total
  } finally {
    loading.value = false
  }
}

/**
 * 加载各类型服务器列表，供部署配置下拉选择
 */
const loadServers = async () => {
  try {
    const [ssh, docker, k8s] = await Promise.all([
      serverAPI.listByType('ssh'),
      serverAPI.listByType('docker_registry'),
      serverAPI.listByType('k8s')
    ])
    sshServers.value = ssh || []
    dockerServers.value = docker || []
    k8sServers.value = k8s || []
  } catch (e) {
    // 服务器列表加载失败不阻塞项目操作
  }
}

/**
 * 加载 Docker 部署模板列表
 */
const loadDockerTemplates = async (projectType) => {
  try {
    const templates = await deployHelperAPI.getTemplates(projectType ? { type: projectType } : {})
    dockerTemplates.value = templates || []
  } catch (e) {
    // 模板加载失败不阻塞
  }
}

/**
 * 检查 AI 功能是否可用
 */
const checkAIStatus = async () => {
  try {
    const res = await deployHelperAPI.getAIStatus()
    aiEnabled.value = res?.enabled || false
  } catch (e) {
    aiEnabled.value = false
  }
}

/**
 * 根据项目类型自动推荐 Docker 配置
 */
const autoRecommendDockerConfig = () => {
  const typePortMap = {
    frontend: 80,
    backend: 8080,
    fullstack: 8080,
    static: 80,
    database: 3306
  }

  const typeTemplateMap = {
    frontend: 'frontend-nginx',
    backend: 'backend-go',
    fullstack: 'backend-node',
    static: 'static-site',
    database: 'mysql-db'
  }

  dockerSimpleForm.port = typePortMap[projectForm.type] || 8080
  dockerSimpleForm.template_id = typeTemplateMap[projectForm.type] || 'static-site'
  dockerSimpleForm.app_name = projectForm.name ? projectForm.name.toLowerCase().replace(/[^a-z0-9]/g, '-') : 'my-app'
  dockerSimpleForm.auto_restart = true

  const template = dockerTemplates.value.find(t => t.id === dockerSimpleForm.template_id)
  if (template) {
    aiExplanation.value = `💡 已为您的 <strong>${projectForm.type === 'frontend' ? '前端项目' : projectForm.type === 'backend' ? '后端项目' : projectForm.type}</strong> 推荐了 <strong>${template.name}</strong> 模板。<br>
    默认端口：<strong>${dockerSimpleForm.port}</strong>，应用名称：<strong>${dockerSimpleForm.app_name}</strong><br>
    如果这些配置符合您的需求，直接保存即可！`
  }
}

/**
 * 模板变更时自动更新配置
 */
const onTemplateChange = (templateId) => {
  const template = dockerTemplates.value.find(t => t.id === templateId)
  if (template) {
    try {
      const config = template.config_yaml
      const portMatch = config.match(/ports:\s*\n\s*-\s*"?(\d+):/)
      if (portMatch) {
        dockerSimpleForm.port = parseInt(portMatch[1])
      }
    } catch (e) {}
  }
}

/**
 * AI 智能生成 Docker 配置
 */
const aiGenerateDockerConfig = async () => {
  aiGenerating.value = true
  try {
    const res = await deployHelperAPI.generateConfig({
      project_name: dockerSimpleForm.app_name,
      project_type: projectForm.type,
      port: String(dockerSimpleForm.port),
      template_id: dockerSimpleForm.template_id,
      tech_stack: '',
      use_ai: true
    })

    ElMessage.success('AI 配置生成成功！')
    aiExplanation.value = '🤖 AI 已根据您的项目特点智能定制了配置，您可以直接使用！'

    // 尝试解析 AI 返回的配置，更新表单
    try {
      const config = res.config
      const portMatch = config.match(/ports:\s*\n\s*-\s*"?(\d+):/)
      if (portMatch) {
        dockerSimpleForm.port = parseInt(portMatch[1])
      }
      const imageMatch = config.match(/image_name:\s*['"]?([^\s'"\n]+)/)
      if (imageMatch) {
        dockerSimpleForm.app_name = imageMatch[1].replace(/[^a-z0-9-]/g, '-')
      }
    } catch (e) {}
  } catch (e) {
    ElMessage.error('AI 生成失败，已使用默认配置')
  } finally {
    aiGenerating.value = false
  }
}

/**
 * 将 Docker 简化表单转换为完整的 dockerForm
 */
const syncDockerSimpleToForm = () => {
  const template = dockerTemplates.value.find(t => t.id === dockerSimpleForm.template_id)
  if (template) {
    try {
      // 先从模板解析基础配置
      const configStr = template.config_yaml
      const configLines = configStr.split('\n')
      let dockerfile = ''
      let inDockerfile = false

      for (const line of configLines) {
        if (line.includes('dockerfile:')) {
          const match = line.match(/dockerfile:\s*['"]?([^'"\n]+)/)
          if (match) {
            dockerfile = match[1]
          }
          if (line.includes('|')) {
            inDockerfile = true
          }
        } else if (inDockerfile && (line.startsWith(' ') || line.startsWith('\t'))) {
          dockerfile += '\n' + line.trim()
        } else if (inDockerfile) {
          inDockerfile = false
        }
      }

      if (dockerfile && !dockerfile.includes('\n')) {
        dockerForm.dockerfile = dockerfile
      }
    } catch (e) {}
  }

  dockerForm.image_name = dockerSimpleForm.app_name
  dockerForm.image_tag = 'latest'
  dockerForm.context = '.'
  dockerForm.registry = dockerSimpleForm.registry
  dockerForm.registry_username = dockerSimpleForm.registry_username
  dockerForm.registry_password = dockerSimpleForm.registry_password
  dockerForm.restart_policy = dockerSimpleForm.auto_restart ? 'unless-stopped' : 'no'
  dockerForm.env_text = dockerSimpleForm.env_text

  // 根据项目类型推断容器端口
  let containerPort = 80
  if (projectForm.type === 'backend') containerPort = 8080
  if (projectForm.type === 'database') containerPort = 3306

  dockerForm.ports = [{
    host: String(dockerSimpleForm.port),
    container: String(containerPort)
  }]
}

/**
 * 将完整的 dockerForm 转换为简化表单（用于编辑时）
 */
const syncDockerFormToSimple = () => {
  if (dockerForm.ports && dockerForm.ports.length > 0 && dockerForm.ports[0].host) {
    dockerSimpleForm.port = parseInt(dockerForm.ports[0].host) || 8080
  }
  dockerSimpleForm.app_name = dockerForm.image_name || projectForm.name?.toLowerCase().replace(/[^a-z0-9]/g, '-') || 'my-app'
  dockerSimpleForm.auto_restart = dockerForm.restart_policy !== 'no'
  dockerSimpleForm.env_text = dockerForm.env_text || ''
  dockerSimpleForm.registry = dockerForm.registry || ''
  dockerSimpleForm.registry_username = dockerForm.registry_username || ''
  dockerSimpleForm.registry_password = dockerForm.registry_password || ''
}

// 监听项目类型变化，自动推荐配置
watch(() => projectForm.type, () => {
  if (projectForm.deploy_type === 'docker') {
    autoRecommendDockerConfig()
  }
})

// 监听部署方式变化
watch(() => projectForm.deploy_type, (newType) => {
  if (newType === 'docker') {
    loadDockerTemplates(projectForm.type).then(() => {
      autoRecommendDockerConfig()
    })
    checkAIStatus()
  }
})

/**
 * 打开新建项目对话框
 * @description 重置表单并加载服务器列表
 */
const openCreateDialog = async () => {
  isEdit.value = false
  editId.value = null
  showAdvanced.value = false
  showFieldHelps.value = false
  showAdvancedFieldHelps.value = false
  showRegistryHelps.value = false
  aiExplanation.value = ''
  Object.assign(projectForm, {
    name: '', description: '', type: 'frontend',
    git_url: '', git_branch: 'main', git_auth_type: 'none',
    git_username: '', git_password: '', git_key_path: '',
    deploy_type: 'ssh', deploy_config: '', env_vars: ''
  })
  resetDeployForms()
  await loadServers()
  await loadDockerTemplates('frontend')
  await checkAIStatus()
  showCreateDialog.value = true
}

/**
 * 重置所有部署配置表单
 */
const resetDeployForms = () => {
  Object.assign(sshForm, {
    server_ids: [], auth_mode: 'inherit', auth_type: 'password',
    username: '', password: '', key_path: '', source: '',
    target: '', parallel: true, pre_commands_text: '', post_commands_text: ''
  })
  Object.assign(dockerForm, {
    registry_server_id: null, image_name: '', image_tag: 'latest',
    dockerfile: 'Dockerfile', context: '.', registry: '',
    registry_username: '', registry_password: '',
    ports: [{ host: '', container: '' }], env_text: '', restart_policy: 'unless-stopped'
  })
  Object.assign(k8sForm, {
    cluster_server_id: null, namespace: 'default', deployment: '',
    image: '', image_tag: 'latest', replicas: 2, container_port: 8080,
    strategy: 'RollingUpdate', max_surge: '25%', max_unavailable: '25%',
    cpu_request: '', memory_request: '', cpu_limit: '', memory_limit: '',
    env_text: '', service_type: 'ClusterIP', service_port: 80
  })
}

/**
 * 部署方式切换时重置对应配置
 */
const onDeployTypeChange = () => {
  resetDeployForms()
}

/**
 * SSH 认证模式切换时重置凭据字段
 */
const onSSHAuthModeChange = () => {
  sshForm.username = ''
  sshForm.password = ''
  sshForm.key_path = ''
}

/**
 * 将结构化表单数据序列化为 YAML 格式的 deploy_config
 * @returns {string} YAML 格式的部署配置
 */
const serializeDeployConfig = () => {
  if (projectForm.deploy_type === 'ssh') {
    const hosts = sshForm.server_ids.map(id => {
      const srv = sshServers.value.find(s => s.id === id)
      return srv ? `${srv.host}:${srv.port}` : ''
    }).filter(Boolean)

    const config = { hosts }
    if (sshForm.auth_mode === 'custom') {
      config.username = sshForm.username
      if (sshForm.auth_type === 'password') {
        config.password = sshForm.password
      } else {
        config.key_path = sshForm.key_path
      }
    }
    if (sshForm.source) config.source = sshForm.source
    if (sshForm.target) config.target = sshForm.target
    config.parallel = sshForm.parallel
    if (sshForm.pre_commands_text) {
      config.pre_commands = sshForm.pre_commands_text.split('\n').filter(l => l.trim())
    }
    if (sshForm.post_commands_text) {
      config.post_commands = sshForm.post_commands_text.split('\n').filter(l => l.trim())
    }
    return JSON.stringify(config)

  } else if (projectForm.deploy_type === 'docker') {
    const config = {}
    if (dockerForm.registry_server_id) {
      const srv = dockerServers.value.find(s => s.id === dockerForm.registry_server_id)
      if (srv) config.registry = srv.host
    } else if (dockerForm.registry) {
      config.registry = dockerForm.registry
      if (dockerForm.registry_username) config.registry_username = dockerForm.registry_username
      if (dockerForm.registry_password) config.registry_password = dockerForm.registry_password
    }
    if (dockerForm.image_name) config.image_name = dockerForm.image_name
    if (dockerForm.image_tag) config.image_tag = dockerForm.image_tag
    if (dockerForm.dockerfile) config.dockerfile = dockerForm.dockerfile
    if (dockerForm.context) config.context = dockerForm.context
    const ports = dockerForm.ports
      .filter(p => p.host && p.container)
      .map(p => `${p.host}:${p.container}`)
    if (ports.length) config.ports = ports
    if (dockerForm.env_text) {
      config.env_vars = {}
      dockerForm.env_text.split('\n').filter(l => l.includes('=')).forEach(line => {
        const [k, ...v] = line.split('=')
        config.env_vars[k.trim()] = v.join('=').trim()
      })
    }
    if (dockerForm.restart_policy) config.restart_policy = dockerForm.restart_policy
    return JSON.stringify(config)

  } else if (projectForm.deploy_type === 'k8s') {
    const config = {}
    if (k8sForm.cluster_server_id) {
      const srv = k8sServers.value.find(s => s.id === k8sForm.cluster_server_id)
      if (srv) config.api_server = `${srv.host}:${srv.port}`
    }
    if (k8sForm.namespace) config.namespace = k8sForm.namespace
    if (k8sForm.deployment) config.deployment = k8sForm.deployment
    if (k8sForm.image) config.image = k8sForm.image
    if (k8sForm.image_tag) config.image_tag = k8sForm.image_tag
    config.replicas = k8sForm.replicas
    config.container_port = k8sForm.container_port
    if (k8sForm.strategy) config.strategy = k8sForm.strategy
    if (k8sForm.max_surge) config.max_surge = k8sForm.max_surge
    if (k8sForm.max_unavailable) config.max_unavailable = k8sForm.max_unavailable
    const resources = {}
    if (k8sForm.cpu_request) resources.cpu = k8sForm.cpu_request
    if (k8sForm.memory_request) resources.memory = k8sForm.memory_request
    if (k8sForm.cpu_limit) resources.cpu_limit = k8sForm.cpu_limit
    if (k8sForm.memory_limit) resources.memory_limit = k8sForm.memory_limit
    if (Object.keys(resources).length) config.resources = resources
    if (k8sForm.env_text) {
      config.env_vars = {}
      k8sForm.env_text.split('\n').filter(l => l.includes('=')).forEach(line => {
        const [k, ...v] = line.split('=')
        config.env_vars[k.trim()] = v.join('=').trim()
      })
    }
    if (k8sForm.service_type) config.service_type = k8sForm.service_type
    if (k8sForm.service_port) config.service_port = k8sForm.service_port
    return JSON.stringify(config)
  }
  return ''
}

/**
 * 将 YAML 格式的 deploy_config 反序列化到结构化表单
 * @param {string} configStr - JSON 格式的部署配置
 */
const deserializeDeployConfig = (configStr) => {
  if (!configStr) return
  try {
    const config = JSON.parse(configStr)

    if (projectForm.deploy_type === 'ssh') {
      // 根据 hosts 匹配已注册的服务器
      if (config.hosts) {
        sshForm.server_ids = config.hosts.map(hostPort => {
          const srv = sshServers.value.find(s => {
            return hostPort === `${s.host}:${s.port}` || hostPort === s.host
          })
          return srv ? srv.id : null
        }).filter(Boolean)
      }
      if (config.username) {
        sshForm.auth_mode = 'custom'
        sshForm.username = config.username
      }
      if (config.password) { sshForm.auth_type = 'password'; sshForm.password = config.password }
      if (config.key_path) { sshForm.auth_type = 'key'; sshForm.key_path = config.key_path }
      if (config.source) sshForm.source = config.source
      if (config.target) sshForm.target = config.target
      if (config.parallel !== undefined) sshForm.parallel = config.parallel
      if (config.pre_commands) sshForm.pre_commands_text = config.pre_commands.join('\n')
      if (config.post_commands) sshForm.post_commands_text = config.post_commands.join('\n')

    } else if (projectForm.deploy_type === 'docker') {
      if (config.registry) {
        const srv = dockerServers.value.find(s => s.host === config.registry)
        if (srv) {
          dockerForm.registry_server_id = srv.id
        } else {
          dockerForm.registry = config.registry
        }
      }
      if (config.registry_username) dockerForm.registry_username = config.registry_username
      if (config.registry_password) dockerForm.registry_password = config.registry_password
      if (config.image_name) dockerForm.image_name = config.image_name
      if (config.image_tag) dockerForm.image_tag = config.image_tag
      if (config.dockerfile) dockerForm.dockerfile = config.dockerfile
      if (config.context) dockerForm.context = config.context
      if (config.ports) {
        dockerForm.ports = config.ports.map(p => {
          const [h, c] = p.split(':')
          return { host: h, container: c }
        })
      }
      if (config.env_vars) {
        dockerForm.env_text = Object.entries(config.env_vars).map(([k, v]) => `${k}=${v}`).join('\n')
      }
      if (config.restart_policy) dockerForm.restart_policy = config.restart_policy

    } else if (projectForm.deploy_type === 'k8s') {
      if (config.api_server) {
        const srv = k8sServers.value.find(s => `${s.host}:${s.port}` === config.api_server)
        if (srv) k8sForm.cluster_server_id = srv.id
      }
      if (config.namespace) k8sForm.namespace = config.namespace
      if (config.deployment) k8sForm.deployment = config.deployment
      if (config.image) k8sForm.image = config.image
      if (config.image_tag) k8sForm.image_tag = config.image_tag
      if (config.replicas) k8sForm.replicas = config.replicas
      if (config.container_port) k8sForm.container_port = config.container_port
      if (config.strategy) k8sForm.strategy = config.strategy
      if (config.max_surge) k8sForm.max_surge = config.max_surge
      if (config.max_unavailable) k8sForm.max_unavailable = config.max_unavailable
      if (config.resources) {
        if (config.resources.cpu) k8sForm.cpu_request = config.resources.cpu
        if (config.resources.memory) k8sForm.memory_request = config.resources.memory
        if (config.resources.cpu_limit) k8sForm.cpu_limit = config.resources.cpu_limit
        if (config.resources.memory_limit) k8sForm.memory_limit = config.resources.memory_limit
      }
      if (config.env_vars) {
        k8sForm.env_text = Object.entries(config.env_vars).map(([k, v]) => `${k}=${v}`).join('\n')
      }
      if (config.service_type) k8sForm.service_type = config.service_type
      if (config.service_port) k8sForm.service_port = config.service_port
    }
  } catch (e) {
    // 解析失败时不做处理，用户可重新填写
  }
}

/**
 * 打开编辑项目对话框
 * @param {Object} row - 当前行数据
 */
const editProject = async (row) => {
  isEdit.value = true
  editId.value = row.id
  showAdvanced.value = false
  showFieldHelps.value = false
  showAdvancedFieldHelps.value = false
  showRegistryHelps.value = false
  aiExplanation.value = ''
  Object.assign(projectForm, {
    name: row.name,
    description: row.description || '',
    type: row.type,
    git_url: row.git_url,
    git_branch: row.git_branch || 'main',
    git_auth_type: row.git_auth_type || 'none',
    git_username: row.git_username || '',
    git_password: '',
    git_key_path: row.git_key_path || '',
    deploy_type: row.deploy_type || 'ssh',
    deploy_config: row.deploy_config || '',
    env_vars: row.env_vars || ''
  })
  resetDeployForms()
  await loadServers()
  await loadDockerTemplates(row.type)
  await checkAIStatus()
  deserializeDeployConfig(row.deploy_config)

  // 如果是 Docker 部署，同步到简化表单
  if (row.deploy_type === 'docker') {
    syncDockerFormToSimple()
    aiExplanation.value = `💡 正在编辑项目的 Docker 部署配置。<br>
      基础配置已自动填充，您可以直接保存或调整。`
  }

  showCreateDialog.value = true
}

/**
 * 保存项目（新建或更新）
 */
const saveProject = async () => {
  try {
    // 如果是 Docker 部署，先同步简化表单到完整表单
    if (projectForm.deploy_type === 'docker') {
      syncDockerSimpleToForm()
    }

    await projectFormRef.value.validate()
    saving.value = true

    // 序列化部署配置
    const deployConfig = serializeDeployConfig()

    const data = {
      ...projectForm,
      deploy_config: deployConfig
    }

    if (isEdit.value) {
      await projectAPI.update(editId.value, data)
      ElMessage.success('更新成功')
    } else {
      await projectAPI.create(data)
      ElMessage.success('创建成功')
    }
    showCreateDialog.value = false
    loadData()
  } catch (e) {} finally {
    saving.value = false
  }
}

/**
 * 删除项目
 */
const deleteProject = async (row) => {
  try {
    await ElMessageBox.confirm(`确定删除项目 "${row.name}"?`, '提示', { type: 'warning' })
    await projectAPI.remove(row.id)
    ElMessage.success('删除成功')
    loadData()
  } catch (e) {}
}

/**
 * 触发项目构建
 */
const triggerBuild = async (row) => {
  try {
    await buildAPI.trigger({ project_id: row.id, branch: row.git_branch, trigger_type: 'manual' })
    ElMessage.success('构建已触发')
    router.push('/builds')
  } catch (e) {}
}

const viewDetail = (row) => router.push(`/projects/${row.id}`)
const typeColor = (t) => ({ frontend: 'primary', backend: 'success', fullstack: 'warning' }[t] || 'info')
const typeText = (t) => ({ frontend: '前端', backend: '后端', fullstack: '全栈' }[t] || t)
const deployTypeText = (t) => ({ ssh: 'SSH集群', docker: 'Docker', k8s: 'K8s' }[t] || t)
const formatTime = (t) => t ? new Date(t).toLocaleString() : '-'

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

/* AI 配置助手卡片样式 */
.ai-suggestion-card {
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  border: none;
  margin-bottom: 20px;
}

.ai-suggestion-card :deep(.el-card__body) {
  padding: 16px;
}

.ai-header {
  display: flex;
  align-items: center;
  gap: 12px;
}

.ai-icon {
  font-size: 32px;
}

.ai-title {
  color: white;
  font-weight: bold;
  font-size: 15px;
  margin-bottom: 2px;
}

.ai-desc {
  color: rgba(255, 255, 255, 0.85);
  font-size: 13px;
}

.ai-header .el-button {
  margin-left: auto;
  background: rgba(255, 255, 255, 0.2);
  border: 1px solid rgba(255, 255, 255, 0.3);
  color: white;
}

.ai-header .el-button:hover {
  background: rgba(255, 255, 255, 0.3);
  border-color: rgba(255, 255, 255, 0.5);
}

.ai-explanation {
  margin-top: 12px;
  padding: 12px;
  background: rgba(255, 255, 255, 0.15);
  border-radius: 6px;
  color: white;
  font-size: 13px;
  line-height: 1.6;
  display: flex;
  gap: 8px;
}

.ai-explanation .el-icon {
  flex-shrink: 0;
  margin-top: 2px;
}

/* 帮助提示切换按钮 */
.help-toggle {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px;
  background: #f5f7fa;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  color: #606266;
  margin-bottom: 12px;
  transition: background 0.2s;
}

.help-toggle:hover {
  background: #ebeef5;
}

.help-toggle .help-icon {
  color: #409eff;
}

.help-toggle .arrow-icon {
  margin-left: auto;
  font-size: 12px;
  color: #909399;
}

/* 帮助提示面板 */
.field-helps-panel {
  background: #f8f9fa;
  border-radius: 6px;
  padding: 12px 16px;
  margin-bottom: 16px;
  border-left: 3px solid #409eff;
}

.field-helps-panel.warning {
  background: #fdf6ec;
  border-left-color: #e6a23c;
}

.help-item {
  font-size: 13px;
  line-height: 1.8;
  color: #606266;
}

.help-item + .help-item {
  margin-top: 4px;
}

.help-label {
  font-weight: 500;
  color: #303133;
  margin-right: 4px;
}

.help-text strong {
  color: #409eff;
}

/* 分隔标题 */
.divider-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 500;
  color: #303133;
}

/* 高级配置区域 */
.advanced-config {
  padding-top: 8px;
}

/* 表单项样式调整 */
:deep(.el-form-item) {
  margin-bottom: 18px;
}

:deep(.el-divider__text) {
  background-color: #f5f7fa;
}

:deep(.el-card.is-always-shadow) {
  background-color: #f5f7fa;
}
</style>
