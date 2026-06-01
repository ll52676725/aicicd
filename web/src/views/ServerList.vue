<!--
  @file 服务器管理页面 ServerList.vue
  @description CI/CD 平台的服务器管理页面，管理 SSH 主机、Docker 仓库、K8s 集群等部署目标。
               支持增删改查、连通性测试、标签分组等功能。
-->
<template>
  <div class="page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>服务器管理</span>
          <div class="header-actions">
            <el-input v-model="keyword" placeholder="搜索名称或地址" style="width: 200px; margin-right: 12px" clearable @input="loadData" />
            <el-select v-model="typeFilter" placeholder="服务器类型" clearable style="width: 140px; margin-right: 12px" @change="loadData">
              <el-option label="SSH 主机" value="ssh" />
              <el-option label="Docker 仓库" value="docker_registry" />
              <el-option label="K8s 集群" value="k8s" />
            </el-select>
            <el-button type="primary" @click="openCreateDialog">
              <el-icon><Plus /></el-icon>
              添加服务器
            </el-button>
          </div>
        </div>
      </template>

      <el-table :data="list" style="width: 100%" v-loading="loading">
        <el-table-column prop="name" label="名称" min-width="120" />
        <el-table-column prop="type" label="类型" width="120">
          <template #default="{ row }">
            <el-tag :type="typeColor(row.type)" size="small">{{ typeText(row.type) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="地址" min-width="200">
          <template #default="{ row }">
            {{ row.host }}:{{ row.port }}
          </template>
        </el-table-column>
        <el-table-column prop="username" label="用户名" width="120" />
        <el-table-column prop="tags" label="标签" width="140">
          <template #default="{ row }">
            <template v-if="row.tags">
              <el-tag v-for="tag in row.tags.split(',')" :key="tag" size="small" style="margin-right: 4px">{{ tag.trim() }}</el-tag>
            </template>
            <span v-else style="color: #c0c4cc">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'" size="small">
              {{ row.status === 1 ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="160" show-overflow-tooltip />
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button type="success" link @click="testConnection(row)" :loading="testingId === row.id">测试连接</el-button>
            <el-button type="primary" link @click="editServer(row)">编辑</el-button>
            <el-button type="danger" link @click="deleteServer(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <el-pagination
        v-model:current-page="page"
        v-model:page-size="size"
        :total="total"
        :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next, jumper"
        @size-change="loadData"
        @current-change="loadData"
        style="margin-top: 16px; justify-content: flex-end"
      />
    </el-card>

    <!-- 新建/编辑服务器对话框 -->
    <el-dialog v-model="showDialog" :title="isEdit ? '编辑服务器' : '添加服务器'" width="600px" destroy-on-close>
      <el-form :model="form" :rules="formRules" ref="formRef" label-width="100px">
        <el-form-item label="名称" prop="name">
          <el-input v-model="form.name" placeholder="给服务器起个名字，如：生产服务器1" />
        </el-form-item>
        <el-form-item label="类型" prop="type">
          <el-select v-model="form.type" style="width: 100%" @change="onTypeChange">
            <el-option label="SSH 主机" value="ssh" />
            <el-option label="Docker 仓库" value="docker_registry" />
            <el-option label="K8s 集群" value="k8s" />
          </el-select>
        </el-form-item>
        <el-row :gutter="20">
          <el-col :span="16">
            <el-form-item label="主机地址" prop="host">
              <el-input v-model="form.host" :placeholder="hostPlaceholder" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="端口">
              <el-input v-model.number="form.port" type="number" :min="1" :max="65535" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item v-if="form.type !== 'docker_registry'" label="用户名">
          <el-input v-model="form.username" :placeholder="form.type === 'ssh' ? 'SSH 登录用户名，如 root 或 deploy' : 'K8s API 用户名'" />
        </el-form-item>
        <el-form-item v-if="form.type === 'ssh'" label="认证方式">
          <el-radio-group v-model="form.auth_type">
            <el-radio value="password">密码</el-radio>
            <el-radio value="key">SSH 密钥</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.type === 'ssh' && form.auth_type === 'password'" label="密码">
          <el-input v-model="form.password" type="password" show-password placeholder="SSH 登录密码" />
        </el-form-item>
        <el-form-item v-if="form.type === 'ssh' && form.auth_type === 'key'" label="SSH 私钥路径">
          <el-input v-model="form.key_path" placeholder="如 /home/deploy/.ssh/id_rsa 或 C:\Users\xxx\.ssh\id_rsa" />
        </el-form-item>
        <el-form-item v-if="form.type === 'docker_registry'" label="仓库用户名">
          <el-input v-model="form.username" placeholder="Docker Registry 用户名" />
        </el-form-item>
        <el-form-item v-if="form.type === 'docker_registry'" label="仓库密码">
          <el-input v-model="form.password" type="password" show-password placeholder="Docker Registry 密码" />
        </el-form-item>
        <el-form-item v-if="form.type === 'k8s'" label="KubeConfig">
          <el-input v-model="form.kube_config" type="textarea" :rows="5" placeholder="粘贴 kubeconfig 文件内容" />
        </el-form-item>
        <el-form-item label="标签">
          <el-input v-model="form.tags" placeholder="用逗号分隔，如：生产环境,北京机房" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" placeholder="服务器用途或注意事项" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showDialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveServer">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { serverAPI } from '../api'

const list = ref([])
const loading = ref(false)
const total = ref(0)
const page = ref(1)
const size = ref(10)
const keyword = ref('')
const typeFilter = ref('')

const showDialog = ref(false)
const isEdit = ref(false)
const editId = ref(null)
const saving = ref(false)
const testingId = ref(null)
const formRef = ref()

const form = reactive({
  name: '',
  type: 'ssh',
  host: '',
  port: 22,
  username: '',
  password: '',
  key_path: '',
  kube_config: '',
  auth_type: 'password',
  tags: '',
  remark: ''
})

const formRules = {
  name: [{ required: true, message: '请输入服务器名称', trigger: 'blur' }],
  type: [{ required: true, message: '请选择服务器类型', trigger: 'change' }],
  host: [{ required: true, message: '请输入主机地址', trigger: 'blur' }]
}

const hostPlaceholder = computed(() => {
  if (form.type === 'ssh') return '如 192.168.1.10'
  if (form.type === 'docker_registry') return '如 registry.example.com'
  if (form.type === 'k8s') return '如 https://k8s-api.example.com'
  return ''
})

const typeColor = (t) => ({ ssh: 'primary', docker_registry: 'success', k8s: 'warning' }[t] || 'info')
const typeText = (t) => ({ ssh: 'SSH 主机', docker_registry: 'Docker 仓库', k8s: 'K8s 集群' }[t] || t)

const onTypeChange = () => {
  if (form.type === 'ssh') form.port = 22
  else if (form.type === 'docker_registry') form.port = 443
  else if (form.type === 'k8s') form.port = 6443
  form.auth_type = 'password'
}

/**
 * 加载服务器列表
 */
const loadData = async () => {
  loading.value = true
  try {
    const params = { page: page.value, size: size.value }
    if (keyword.value) params.keyword = keyword.value
    if (typeFilter.value) params.type = typeFilter.value
    const result = await serverAPI.list(params)
    list.value = result.list
    total.value = result.total
  } finally {
    loading.value = false
  }
}

/**
 * 打开新建对话框
 */
const openCreateDialog = () => {
  isEdit.value = false
  editId.value = null
  Object.assign(form, {
    name: '', type: 'ssh', host: '', port: 22,
    username: '', password: '', key_path: '', kube_config: '',
    auth_type: 'password', tags: '', remark: ''
  })
  showDialog.value = true
}

/**
 * 打开编辑对话框
 */
const editServer = (row) => {
  isEdit.value = true
  editId.value = row.id
  Object.assign(form, {
    name: row.name,
    type: row.type,
    host: row.host,
    port: row.port,
    username: row.username || '',
    password: '',
    key_path: row.key_path || '',
    kube_config: '',
    auth_type: row.key_path ? 'key' : 'password',
    tags: row.tags || '',
    remark: row.remark || ''
  })
  showDialog.value = true
}

/**
 * 保存服务器配置
 */
const saveServer = async () => {
  try {
    await formRef.value.validate()
    saving.value = true
    const data = {
      name: form.name,
      type: form.type,
      host: form.host,
      port: form.port,
      username: form.username,
      password: form.password,
      key_path: form.type === 'ssh' && form.auth_type === 'key' ? form.key_path : '',
      kube_config: form.type === 'k8s' ? form.kube_config : '',
      tags: form.tags,
      remark: form.remark
    }
    if (isEdit.value) {
      await serverAPI.update(editId.value, data)
      ElMessage.success('更新成功')
    } else {
      await serverAPI.create(data)
      ElMessage.success('添加成功')
    }
    showDialog.value = false
    loadData()
  } catch (e) {} finally {
    saving.value = false
  }
}

/**
 * 删除服务器
 */
const deleteServer = async (row) => {
  try {
    await ElMessageBox.confirm(`确定删除服务器 "${row.name}"?`, '提示', { type: 'warning' })
    await serverAPI.remove(row.id)
    ElMessage.success('删除成功')
    loadData()
  } catch (e) {}
}

/**
 * 测试服务器连通性
 */
const testConnection = async (row) => {
  testingId.value = row.id
  try {
    const result = await serverAPI.test(row.id)
    if (result.connected) {
      ElMessage.success(result.message)
    } else {
      ElMessage.error(result.message)
    }
  } catch (e) {} finally {
    testingId.value = null
  }
}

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
</style>
