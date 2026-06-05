<template>
  <div class="adventure-page">
    <el-row :gutter="20">
      <el-col :span="8">
        <el-card class="player-card">
          <template #header>
            <div class="card-header">
              <span>🧙 冒险者档案</span>
            </div>
          </template>
          <div class="player-info">
            <div class="player-avatar">
              <span class="avatar">{{ player?.avatar || '🧙' }}</span>
              <el-tag :type="getClassType(player?.class)" size="small" class="class-tag">
                {{ getClassName(player?.class) }}
              </el-tag>
            </div>
            <div class="player-detail">
              <h3>{{ user?.nickname || user?.username }}</h3>
              <p class="title">{{ player?.title || '代码王国新兵' }}</p>
              <div class="level-info">
                <span class="level-badge">Lv.{{ player?.level || 1 }}</span>
              </div>
            </div>
          </div>
          <div class="exp-bar">
            <div class="exp-label">
              <span>经验值</span>
              <span>{{ player?.exp || 0 }} / {{ player?.max_exp || 100 }}</span>
            </div>
            <el-progress :percentage="expPercentage" :color="expColor" />
          </div>
          <div class="stats-row">
            <div class="stat-item">
              <span class="stat-icon">💰</span>
              <span class="stat-value">{{ player?.gold || 0 }}</span>
              <span class="stat-label">金币</span>
            </div>
            <div class="stat-item">
              <span class="stat-icon">⭐</span>
              <span class="stat-value">{{ player?.skill_points || 0 }}</span>
              <span class="stat-label">技能点</span>
            </div>
          </div>
        </el-card>

        <el-card class="stats-card" style="margin-top: 20px;">
          <template #header>
            <div class="card-header">
              <span>📊 战绩统计</span>
            </div>
          </template>
          <div class="stats-grid">
            <div class="stat-box">
              <div class="stat-number">{{ stats?.build_count || 0 }}</div>
              <div class="stat-name">构建次数</div>
            </div>
            <div class="stat-box">
              <div class="stat-number success">{{ stats?.build_success || 0 }}</div>
              <div class="stat-name">构建成功</div>
            </div>
            <div class="stat-box">
              <div class="stat-number">{{ stats?.deploy_count || 0 }}</div>
              <div class="stat-name">部署次数</div>
            </div>
            <div class="stat-box">
              <div class="stat-number success">{{ stats?.deploy_success || 0 }}</div>
              <div class="stat-name">部署成功</div>
            </div>
            <div class="stat-box">
              <div class="stat-number">{{ stats?.project_count || 0 }}</div>
              <div class="stat-name">创建项目</div>
            </div>
            <div class="stat-box">
              <div class="stat-number primary">{{ stats?.achievement_count || 0 }}</div>
              <div class="stat-name">获得成就</div>
            </div>
          </div>
        </el-card>
      </el-col>

      <el-col :span="16">
        <el-card class="achievements-card">
          <template #header>
            <div class="card-header">
              <span>🏆 成就殿堂</span>
              <el-tag type="info">{{ unlockedAchievements.length }}/{{ allAchievements.length }}</el-tag>
            </div>
          </template>
          <div class="achievements-grid">
            <div
              v-for="achievement in allAchievements"
              :key="achievement.id"
              class="achievement-item"
              :class="{ unlocked: isAchievementUnlocked(achievement.id) }"
            >
              <div class="achievement-icon" :class="achievement.rarity">
                {{ achievement.icon }}
              </div>
              <div class="achievement-info">
                <div class="achievement-name">{{ achievement.name }}</div>
                <div class="achievement-desc">{{ achievement.description }}</div>
                <div class="achievement-reward">
                  <el-tag size="small" v-if="achievement.reward_exp">+{{ achievement.reward_exp }} EXP</el-tag>
                  <el-tag size="small" type="warning" v-if="achievement.reward_gold">+{{ achievement.reward_gold }} 💰</el-tag>
                </div>
              </div>
              <div class="achievement-status" v-if="isAchievementUnlocked(achievement.id)">
                <el-icon :size="20" color="#67c23a"><Check /></el-icon>
              </div>
            </div>
          </div>
        </el-card>

        <el-card class="leaderboard-card" style="margin-top: 20px;">
          <template #header>
            <div class="card-header">
              <span>🏅 排行榜</span>
            </div>
          </template>
          <el-table :data="leaderboard" stripe style="width: 100%">
            <el-table-column label="排名" width="80">
              <template #default="{ $index }">
                <span v-if="$index === 0" class="rank-badge gold">🥇</span>
                <span v-else-if="$index === 1" class="rank-badge silver">🥈</span>
                <span v-else-if="$index === 2" class="rank-badge bronze">🥉</span>
                <span v-else class="rank-number">{{ $index + 1 }}</span>
              </template>
            </el-table-column>
            <el-table-column label="玩家">
              <template #default="{ row }">
                <div class="player-rank-info">
                  <span class="rank-avatar">{{ row.player?.avatar || '🧙' }}</span>
                  <span>{{ row.nickname || row.username }}</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column prop="player.level" label="等级" width="100" align="center">
              <template #default="{ row }">
                <el-tag type="primary">Lv.{{ row.player?.level }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="player.exp" label="经验" width="120" align="center">
              <template #default="{ row }">
                {{ row.player?.exp }}
              </template>
            </el-table-column>
            <el-table-column prop="player.gold" label="金币" width="100" align="center">
              <template #default="{ row }">
                💰 {{ row.player?.gold }}
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { gameAPI } from '../../api'
import { Check } from '@element-plus/icons-vue'

const player = ref(null)
const user = ref(null)
const stats = ref(null)
const allAchievements = ref([])
const unlockedAchievements = ref([])
const leaderboard = ref([])

const expPercentage = computed(() => {
  if (!player.value) return 0
  return Math.round((player.value.exp / player.value.max_exp) * 100)
})

const expColor = computed(() => {
  const p = expPercentage.value
  if (p < 30) return '#909399'
  if (p < 60) return '#409eff'
  if (p < 90) return '#e6a23c'
  return '#67c23a'
})

const getClassType = (cls) => {
  const types = {
    warrior: 'danger',
    mage: 'primary',
    archer: 'success'
  }
  return types[cls] || 'info'
}

const getClassName = (cls) => {
  const names = {
    warrior: '构建战士',
    mage: '部署法师',
    archer: '运维射手'
  }
  return names[cls] || '新手'
}

const isAchievementUnlocked = (id) => {
  return unlockedAchievements.value.some(a => a.achievement_id === id)
}

const loadData = async () => {
  try {
    user.value = JSON.parse(localStorage.getItem('user') || '{}')
    player.value = await gameAPI.getPlayer()
    stats.value = await gameAPI.getPlayerStats()
    allAchievements.value = await gameAPI.getAchievements()
    unlockedAchievements.value = await gameAPI.getPlayerAchievements()
    leaderboard.value = await gameAPI.getLeaderboard(10)
  } catch (e) {
    console.error('加载数据失败', e)
  }
}

onMounted(() => {
  loadData()
})
</script>

<style scoped>
.adventure-page {
  padding: 0;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-weight: bold;
}

.player-card .player-info {
  display: flex;
  gap: 16px;
  margin-bottom: 20px;
}

.player-avatar {
  position: relative;
}

.avatar {
  font-size: 64px;
  display: block;
}

.class-tag {
  position: absolute;
  bottom: -8px;
  left: 50%;
  transform: translateX(-50%);
}

.player-detail h3 {
  margin: 0 0 8px 0;
  font-size: 20px;
}

.title {
  margin: 0 0 12px 0;
  color: #909399;
  font-size: 14px;
}

.level-badge {
  display: inline-block;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  color: white;
  padding: 4px 12px;
  border-radius: 12px;
  font-weight: bold;
}

.exp-bar {
  margin-bottom: 20px;
}

.exp-label {
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
  font-size: 14px;
  color: #606266;
}

.stats-row {
  display: flex;
  gap: 20px;
}

.stat-item {
  flex: 1;
  text-align: center;
  padding: 12px;
  background: #f5f7fa;
  border-radius: 8px;
}

.stat-icon {
  font-size: 24px;
  display: block;
  margin-bottom: 4px;
}

.stat-value {
  font-size: 20px;
  font-weight: bold;
  display: block;
}

.stat-label {
  font-size: 12px;
  color: #909399;
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 12px;
}

.stat-box {
  text-align: center;
  padding: 16px 8px;
  background: linear-gradient(135deg, #f5f7fa 0%, #e4e7ed 100%);
  border-radius: 8px;
}

.stat-number {
  font-size: 24px;
  font-weight: bold;
  color: #303133;
}

.stat-number.success {
  color: #67c23a;
}

.stat-number.primary {
  color: #409eff;
}

.stat-name {
  font-size: 12px;
  color: #909399;
  margin-top: 4px;
}

.achievements-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}

.achievement-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  background: #f5f7fa;
  border-radius: 8px;
  opacity: 0.5;
  transition: all 0.3s;
}

.achievement-item.unlocked {
  opacity: 1;
  background: linear-gradient(135deg, #e1f3d8 0%, #f0f9eb 100%);
}

.achievement-icon {
  width: 48px;
  height: 48px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 28px;
  border-radius: 50%;
  background: white;
  flex-shrink: 0;
}

.achievement-icon.common {
  box-shadow: 0 2px 8px rgba(0,0,0,0.1);
}

.achievement-icon.uncommon {
  box-shadow: 0 2px 8px rgba(103, 194, 58, 0.3);
}

.achievement-icon.rare {
  box-shadow: 0 2px 8px rgba(64, 158, 255, 0.3);
}

.achievement-icon.epic {
  box-shadow: 0 2px 8px rgba(147, 81, 224, 0.3);
}

.achievement-icon.legendary {
  box-shadow: 0 2px 12px rgba(230, 162, 60, 0.5);
}

.achievement-info {
  flex: 1;
  min-width: 0;
}

.achievement-name {
  font-weight: bold;
  margin-bottom: 4px;
}

.achievement-desc {
  font-size: 12px;
  color: #909399;
  margin-bottom: 6px;
}

.achievement-reward {
  display: flex;
  gap: 6px;
}

.achievement-status {
  flex-shrink: 0;
}

.rank-badge {
  font-size: 24px;
}

.rank-number {
  font-weight: bold;
  color: #909399;
}

.player-rank-info {
  display: flex;
  align-items: center;
  gap: 8px;
}

.rank-avatar {
  font-size: 20px;
}
</style>
