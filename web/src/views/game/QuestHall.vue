<template>
  <div class="quest-hall-page">
    <el-row :gutter="20">
      <el-col :span="16">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>📋 我的任务</span>
              <el-button type="primary" size="small" @click="refreshQuests" :loading="refreshing">
                <el-icon><Refresh /></el-icon>
                刷新日常
              </el-button>
            </div>
          </template>

          <el-tabs v-model="activeTab">
            <el-tab-pane label="日常任务" name="daily">
              <div class="quest-list">
                <div
                  v-for="quest in dailyQuests"
                  :key="quest.id"
                  class="quest-item"
                  :class="getQuestStatusClass(quest)"
                >
                  <div class="quest-icon" :class="quest.quest?.rarity">
                    {{ getQuestIcon(quest.quest?.type) }}
                  </div>
                  <div class="quest-info">
                    <div class="quest-title">
                      <span>{{ quest.quest?.name }}</span>
                      <el-tag :type="getRarityType(quest.quest?.rarity)" size="small">
                        {{ getRarityName(quest.quest?.rarity) }}
                      </el-tag>
                    </div>
                    <div class="quest-desc">{{ quest.quest?.description }}</div>
                    <div class="quest-progress">
                      <el-progress
                        :percentage="Math.round((quest.progress / (quest.quest?.target_value || 1)) * 100)"
                        :color="getProgressColor(quest)"
                        :stroke-width="8"
                      />
                      <span class="progress-text">{{ quest.progress }} / {{ quest.quest?.target_value }}</span>
                    </div>
                    <div class="quest-reward">
                      <span v-if="quest.quest?.reward_exp">🎁 +{{ quest.quest?.reward_exp }} EXP</span>
                      <span v-if="quest.quest?.reward_gold">💰 +{{ quest.quest?.reward_gold }}</span>
                    </div>
                  </div>
                  <div class="quest-action">
                    <el-button
                      v-if="quest.status === 'completed'"
                      type="success"
                      size="small"
                      @click="claimReward(quest.id)"
                    >
                      领取奖励
                    </el-button>
                    <el-tag v-else-if="quest.status === 'claimed'" type="success" size="small">
                      已领取
                    </el-tag>
                    <el-tag v-else type="info" size="small">
                      进行中
                    </el-tag>
                  </div>
                </div>
                <el-empty v-if="dailyQuests.length === 0" description="暂无日常任务" />
              </div>
            </el-tab-pane>

            <el-tab-pane label="主线任务" name="main">
              <div class="quest-list">
                <div
                  v-for="quest in mainQuests"
                  :key="quest.id"
                  class="quest-item"
                  :class="getQuestStatusClass(quest)"
                >
                  <div class="quest-icon" :class="quest.quest?.rarity">
                    {{ getQuestIcon(quest.quest?.type) }}
                  </div>
                  <div class="quest-info">
                    <div class="quest-title">
                      <span>{{ quest.quest?.name }}</span>
                      <el-tag :type="getRarityType(quest.quest?.rarity)" size="small">
                        {{ getRarityName(quest.quest?.rarity) }}
                      </el-tag>
                    </div>
                    <div class="quest-desc">{{ quest.quest?.description }}</div>
                    <div class="quest-progress">
                      <el-progress
                        :percentage="Math.round((quest.progress / (quest.quest?.target_value || 1)) * 100)"
                        :color="getProgressColor(quest)"
                        :stroke-width="8"
                      />
                      <span class="progress-text">{{ quest.progress }} / {{ quest.quest?.target_value }}</span>
                    </div>
                    <div class="quest-reward">
                      <span v-if="quest.quest?.reward_exp">🎁 +{{ quest.quest?.reward_exp }} EXP</span>
                      <span v-if="quest.quest?.reward_gold">💰 +{{ quest.quest?.reward_gold }}</span>
                    </div>
                  </div>
                  <div class="quest-action">
                    <el-button
                      v-if="quest.status === 'completed'"
                      type="success"
                      size="small"
                      @click="claimReward(quest.id)"
                    >
                      领取奖励
                    </el-button>
                    <el-tag v-else-if="quest.status === 'claimed'" type="success" size="small">
                      已领取
                    </el-tag>
                    <el-tag v-else type="info" size="small">
                      进行中
                    </el-tag>
                  </div>
                </div>
                <el-empty v-if="mainQuests.length === 0" description="暂无主线任务" />
              </div>
            </el-tab-pane>
          </el-tabs>
        </el-card>
      </el-col>

      <el-col :span="8">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>🎯 任务指南</span>
            </div>
          </template>
          <div class="guide-content">
            <div class="guide-item">
              <div class="guide-icon">⚡</div>
              <div class="guide-text">
                <h4>日常任务</h4>
                <p>每天完成日常任务获取经验和金币奖励</p>
              </div>
            </div>
            <div class="guide-item">
              <div class="guide-icon">🏆</div>
              <div class="guide-text">
                <h4>主线任务</h4>
                <p>完成主线任务解锁更多游戏内容</p>
              </div>
            </div>
            <div class="guide-item">
              <div class="guide-icon">💎</div>
              <div class="guide-text">
                <h4>稀有度说明</h4>
                <p>任务稀有度越高，奖励越丰厚：普通 → 优秀 → 稀有 → 史诗 → 传说</p>
              </div>
            </div>
            <div class="guide-item">
              <div class="guide-icon">🔄</div>
              <div class="guide-text">
                <h4>任务刷新</h4>
                <p>日常任务每天自动刷新，也可手动刷新</p>
              </div>
            </div>
          </div>
        </el-card>

        <el-card style="margin-top: 20px;">
          <template #header>
            <div class="card-header">
              <span>📜 最近活动</span>
            </div>
          </template>
          <div class="activity-log">
            <div v-for="log in recentLogs" :key="log.id" class="log-item">
              <span class="log-icon">{{ getActionIcon(log.action_type) }}</span>
              <div class="log-content">
                <div class="log-action">{{ log.action }}</div>
                <div class="log-reward" v-if="log.exp_change || log.gold_change">
                  <span v-if="log.exp_change > 0" class="text-success">+{{ log.exp_change }} EXP</span>
                  <span v-else-if="log.exp_change < 0" class="text-danger">{{ log.exp_change }} EXP</span>
                  <span v-if="log.gold_change > 0" class="text-warning">+{{ log.gold_change }} 💰</span>
                </div>
                <div class="log-time">{{ formatTime(log.created_at) }}</div>
              </div>
            </div>
            <el-empty v-if="recentLogs.length === 0" description="暂无活动记录" />
          </div>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { gameAPI } from '../../api'
import { Refresh } from '@element-plus/icons-vue'

const activeTab = ref('daily')
const playerQuests = ref([])
const recentLogs = ref([])
const refreshing = ref(false)

const dailyQuests = computed(() => {
  return playerQuests.value.filter(q => q.quest?.is_daily)
})

const mainQuests = computed(() => {
  return playerQuests.value.filter(q => !q.quest?.is_daily)
})

const getQuestIcon = (type) => {
  const icons = {
    daily: '📅',
    main: '⭐',
    achievement: '🏆',
    special: '🎁'
  }
  return icons[type] || '📋'
}

const getRarityType = (rarity) => {
  const types = {
    common: 'info',
    uncommon: 'success',
    rare: 'primary',
    epic: 'danger',
    legendary: 'warning'
  }
  return types[rarity] || 'info'
}

const getRarityName = (rarity) => {
  const names = {
    common: '普通',
    uncommon: '优秀',
    rare: '稀有',
    epic: '史诗',
    legendary: '传说'
  }
  return names[rarity] || '普通'
}

const getQuestStatusClass = (quest) => {
  if (quest.status === 'claimed') return 'claimed'
  if (quest.status === 'completed') return 'completed'
  return 'active'
}

const getProgressColor = (quest) => {
  if (quest.status === 'claimed' || quest.status === 'completed') return '#67c23a'
  return '#409eff'
}

const getActionIcon = (type) => {
  const icons = {
    build: '🔨',
    deploy: '🚀',
    project: '📁',
    quest: '🎯',
    achievement: '🏆',
    item: '🎁',
    boss: '⚔️'
  }
  return icons[type] || '📋'
}

const formatTime = (time) => {
  const date = new Date(time)
  const now = new Date()
  const diff = now - date

  if (diff < 60000) return '刚刚'
  if (diff < 3600000) return Math.floor(diff / 60000) + '分钟前'
  if (diff < 86400000) return Math.floor(diff / 3600000) + '小时前'
  return Math.floor(diff / 86400000) + '天前'
}

const loadData = async () => {
  try {
    playerQuests.value = await gameAPI.getPlayerQuests()
    recentLogs.value = (await gameAPI.getGameLogs()).slice(0, 10)
  } catch (e) {
    console.error('加载任务失败', e)
  }
}

const refreshQuests = async () => {
  refreshing.value = true
  try {
    await gameAPI.refreshDailyQuests()
    await loadData()
    ElMessage.success('日常任务已刷新')
  } catch (e) {
    ElMessage.error('刷新失败')
  } finally {
    refreshing.value = false
  }
}

const claimReward = async (questId) => {
  try {
    const result = await gameAPI.claimQuestReward(questId)
    ElMessage.success(`获得 ${result.exp} 经验, ${result.gold} 金币!`)
    await loadData()
  } catch (e) {
    ElMessage.error('领取奖励失败')
  }
}

onMounted(() => {
  loadData()
})
</script>

<style scoped>
.quest-hall-page {
  padding: 0;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-weight: bold;
}

.quest-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.quest-item {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 16px;
  background: #f5f7fa;
  border-radius: 12px;
  transition: all 0.3s;
}

.quest-item.completed {
  background: linear-gradient(135deg, #e1f3d8 0%, #f0f9eb 100%);
}

.quest-item.claimed {
  background: #f5f7fa;
  opacity: 0.6;
}

.quest-icon {
  width: 56px;
  height: 56px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 28px;
  border-radius: 12px;
  background: white;
  flex-shrink: 0;
}

.quest-icon.common {
  box-shadow: 0 2px 8px rgba(0,0,0,0.1);
}

.quest-icon.uncommon {
  box-shadow: 0 2px 8px rgba(103, 194, 58, 0.3);
}

.quest-icon.rare {
  box-shadow: 0 2px 8px rgba(64, 158, 255, 0.3);
}

.quest-icon.epic {
  box-shadow: 0 2px 8px rgba(147, 81, 224, 0.3);
}

.quest-icon.legendary {
  box-shadow: 0 2px 12px rgba(230, 162, 60, 0.5);
}

.quest-info {
  flex: 1;
  min-width: 0;
}

.quest-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: bold;
  margin-bottom: 6px;
}

.quest-desc {
  font-size: 13px;
  color: #606266;
  margin-bottom: 10px;
}

.quest-progress {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 8px;
}

.quest-progress .el-progress {
  flex: 1;
}

.progress-text {
  font-size: 12px;
  color: #909399;
  min-width: 60px;
  text-align: right;
}

.quest-reward {
  display: flex;
  gap: 12px;
  font-size: 13px;
}

.quest-action {
  flex-shrink: 0;
}

.guide-content {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.guide-item {
  display: flex;
  gap: 12px;
  align-items: flex-start;
}

.guide-icon {
  font-size: 28px;
  flex-shrink: 0;
}

.guide-text h4 {
  margin: 0 0 4px 0;
  font-size: 14px;
}

.guide-text p {
  margin: 0;
  font-size: 12px;
  color: #606266;
  line-height: 1.5;
}

.activity-log {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-height: 400px;
  overflow-y: auto;
}

.log-item {
  display: flex;
  gap: 10px;
  padding: 8px;
  background: #f5f7fa;
  border-radius: 8px;
}

.log-icon {
  font-size: 18px;
  flex-shrink: 0;
}

.log-content {
  flex: 1;
  min-width: 0;
}

.log-action {
  font-size: 13px;
  margin-bottom: 2px;
}

.log-reward {
  font-size: 12px;
  margin-bottom: 2px;
}

.log-time {
  font-size: 11px;
  color: #909399;
}

.text-success {
  color: #67c23a;
}

.text-danger {
  color: #f56c6c;
}

.text-warning {
  color: #e6a23c;
}
</style>
