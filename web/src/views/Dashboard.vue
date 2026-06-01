<!--
  @file 仪表盘页面 Dashboard.vue
  @description CI/CD 平台首页仪表盘，展示系统概览信息：
               项目总数、流水线数、构建次数、部署次数等统计卡片，
               构建成功率进度条，快捷操作按钮，以及最近构建记录表格。
-->
<template>
  <div class="dashboard">
    <!-- 统计卡片行：项目总数、流水线数、构建次数、部署次数 -->
    <el-row :gutter="20">
      <el-col :span="6">
        <el-card class="stat-card project">
          <div class="stat-content">
            <div class="stat-icon">
              <el-icon><Folder /></el-icon>
            </div>
            <div class="stat-info">
              <p class="stat-label">项目总数</p>
              <p class="stat-value">{{ stats?.project_count || 0 }}</p>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card pipeline">
          <div class="stat-content">
            <div class="stat-icon">
              <el-icon><List /></el-icon>
            </div>
            <div class="stat-info">
              <p class="stat-label">流水线数</p>
              <p class="stat-value">{{ stats?.pipeline_count || 0 }}</p>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card build">
          <div class="stat-content">
            <div class="stat-icon">
              <el-icon><Tools /></el-icon>
            </div>
            <div class="stat-info">
              <p class="stat-label">构建次数</p>
              <p class="stat-value">{{ stats?.build_count || 0 }}</p>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card class="stat-card deploy">
          <div class="stat-content">
            <div class="stat-icon">
              <el-icon><Upload /></el-icon>
            </div>
            <div class="stat-info">
              <p class="stat-label">部署次数</p>
              <p class="stat-value">{{ stats?.deploy_count || 0 }}</p>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 第二行：构建成功率 + 快捷操作 -->
    <el-row :gutter="20" style="margin-top: 20px">
      <el-col :span="12">
        <!-- 构建成功率可视化 -->
        <el-card>
          <template #header>
            <div class="card-header">
              <span>构建成功率</span>
            </div>
          </template>
          <div class="success-rate">
            <div class="rate-bar">
              <!-- 绿色部分宽度按成功率百分比动态设置 -->
              <div class="rate-success" :style="{ width: successRate + '%' }"></div>
            </div>
            <div class="rate-info">
              <span class="success">成功 {{ stats?.success_builds || 0 }}</span>
              <span class="rate">{{ successRate.toFixed(1) }}%</span>
              <span class="failed">失败 {{ stats?.failed_builds || 0 }}</span>
            </div>
          </div>
        </el-card>
      </el-col>
      <!-- 快捷操作按钮 -->
      <el-col :span="12">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>快捷操作</span>
            </div>
          </template>
          <div class="quick-actions">
            <el-button type="success" size="large" @click="smartDeployRef?.open()">
              🧠 智能部署
            </el-button>
            <el-button type="primary" size="large" @click="$router.push('/projects')">
              <el-icon><FolderAdd /></el-icon>
              新建项目
            </el-button>
            <el-button type="warning" size="large" @click="$router.push('/pipelines')">
              <el-icon><Connection /></el-icon>
              创建流水线
            </el-button>
            <el-button size="large" @click="$router.push('/builds')">
              <el-icon><VideoPlay /></el-icon>
              触发构建
            </el-button>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 最近构建记录表格 -->
    <el-card style="margin-top: 20px">
      <template #header>
        <div class="card-header">
          <span>最近构建</span>
          <el-button type="primary" link @click="$router.push('/builds')">查看全部</el-button>
        </div>
      </template>
      <el-table :data="stats?.recent_builds || []" style="width: 100%">
        <el-table-column prop="build_number" label="构建号" width="100" />
        <el-table-column prop="project_id" label="项目ID" width="100" />
        <el-table-column prop="branch" label="分支" width="120" />
        <!-- 状态列：根据不同状态显示不同颜色的标签 -->
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">
              {{ statusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="trigger_type" label="触发方式" width="120" />
        <el-table-column prop="duration" label="耗时(秒)" width="100" />
        <el-table-column prop="created_at" label="创建时间">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100">
          <template #default="{ row }">
            <el-button type="primary" link @click="$router.push(`/builds/${row.id}`)">详情</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <SmartDeploy ref="smartDeployRef" @success="loadStats" />
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { dashboardAPI } from '../api'
import SmartDeploy from './components/SmartDeploy.vue'

const stats = ref(null)
const smartDeployRef = ref(null)

const loadStats = async () => {
  try {
    stats.value = await dashboardAPI.stats()
  } catch (e) {}
}

/**
 * 构建成功率计算属性
 * @description 根据成功构建数和失败构建数计算成功率百分比，
 *              无构建记录时默认返回 100%
 * @returns {number} 成功率百分比（0-100）
 */
const successRate = computed(() => {
  if (!stats.value) return 0
  const total = (stats.value.success_builds || 0) + (stats.value.failed_builds || 0)
  if (total === 0) return 100
  return ((stats.value.success_builds || 0) / total) * 100
})

/**
 * 获取构建状态对应的标签类型
 * @param {string} status - 构建状态值
 * @returns {string} Element Plus Tag 组件的 type 值
 */
const statusType = (status) => {
  const map = { success: 'success', failed: 'danger', running: 'primary', pending: 'info', cancelled: 'warning' }
  return map[status] || 'info'
}

/**
 * 获取构建状态的中文显示文本
 * @param {string} status - 构建状态值
 * @returns {string} 状态的中文描述
 */
const statusText = (status) => {
  const map = { success: '成功', failed: '失败', running: '运行中', pending: '等待中', cancelled: '已取消' }
  return map[status] || status
}

/**
 * 格式化时间戳为本地时间字符串
 * @param {string} t - ISO 时间字符串
 * @returns {string} 格式化后的本地时间字符串
 */
const formatTime = (t) => t ? new Date(t).toLocaleString() : '-'

onMounted(() => {
  loadStats()
})
</script>

<style scoped>
.stat-card {
  border-radius: 8px;
  overflow: hidden;
}

.stat-card .el-card__body {
  padding: 20px;
}

.stat-content {
  display: flex;
  align-items: center;
  gap: 16px;
}

.stat-icon {
  width: 56px;
  height: 56px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 28px;
  color: #fff;
}

.project .stat-icon { background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); }
.pipeline .stat-icon { background: linear-gradient(135deg, #f093fb 0%, #f5576c 100%); }
.build .stat-icon { background: linear-gradient(135deg, #4facfe 0%, #00f2fe 100%); }
.deploy .stat-icon { background: linear-gradient(135deg, #43e97b 0%, #38f9d7 100%); }

.stat-label {
  color: #999;
  margin: 0;
  font-size: 14px;
}

.stat-value {
  color: #333;
  margin: 0;
  font-size: 28px;
  font-weight: bold;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-weight: bold;
}

.success-rate {
  padding: 20px 0;
}

.rate-bar {
  height: 12px;
  background: #f56c6c;
  border-radius: 6px;
  overflow: hidden;
}

.rate-success {
  height: 100%;
  background: #67c23a;
  transition: width 0.3s;
}

.rate-info {
  display: flex;
  justify-content: space-between;
  margin-top: 12px;
  font-size: 14px;
}

.rate-info .success { color: #67c23a; }
.rate-info .failed { color: #f56c6c; }
.rate-info .rate { font-weight: bold; font-size: 18px; }

.quick-actions {
  display: flex;
  gap: 16px;
  justify-content: center;
  padding: 20px 0;
}

.quick-actions .el-button {
  min-width: 140px;
}
</style>
