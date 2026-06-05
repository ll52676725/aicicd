<template>
  <div class="boss-battle-page">
    <el-row :gutter="20">
      <el-col :span="16">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>⚔️ Boss 战场</span>
            </div>
          </template>

          <div v-if="!currentBattle" class="boss-list">
            <div
              v-for="boss in bosses"
              :key="boss.id"
              class="boss-card"
              :class="`difficulty-${boss.difficulty}`"
            >
              <div class="boss-avatar">
                <span>{{ boss.avatar }}</span>
                <el-tag :type="getDifficultyType(boss.difficulty)" size="small" class="difficulty-tag">
                  {{ getDifficultyName(boss.difficulty) }}
                </el-tag>
              </div>
              <div class="boss-info">
                <h3>{{ boss.name }}</h3>
                <p class="boss-desc">{{ boss.description }}</p>
                <div class="boss-stats">
                  <div class="stat">
                    <span class="stat-label">等级</span>
                    <span class="stat-value">Lv.{{ boss.level }}</span>
                  </div>
                  <div class="stat">
                    <span class="stat-label">生命</span>
                    <span class="stat-value hp">❤️ {{ boss.hp }}</span>
                  </div>
                  <div class="stat">
                    <span class="stat-label">攻击</span>
                    <span class="stat-value atk">⚔️ {{ boss.attack }}</span>
                  </div>
                  <div class="stat">
                    <span class="stat-label">防御</span>
                    <span class="stat-value def">🛡️ {{ boss.defense }}</span>
                  </div>
                </div>
                <div class="boss-reward">
                  <span>🎁 奖励:</span>
                  <el-tag size="small" type="success">+{{ boss.reward_exp }} EXP</el-tag>
                  <el-tag size="small" type="warning">+{{ boss.reward_gold }} 💰</el-tag>
                </div>
              </div>
              <div class="boss-action">
                <el-button type="danger" @click="startBattle(boss.id)">
                  开始挑战
                </el-button>
              </div>
            </div>
          </div>

          <div v-else class="battle-arena">
            <div class="battle-header">
              <h2>⚔️ 战斗中</h2>
              <el-tag type="danger" size="large">VS {{ currentBoss?.name }}</el-tag>
            </div>

            <div class="battle-field">
              <div class="player-side">
                <div class="battle-avatar player">
                  <span>{{ player?.avatar || '🧙' }}</span>
                </div>
                <div class="battle-info">
                  <div class="battle-name">{{ user?.nickname || user?.username }}</div>
                  <div class="hp-bar">
                    <div class="hp-fill player-hp" :style="{ width: playerHpPercent + '%' }"></div>
                    <span class="hp-text">{{ currentBattle?.player_hp_left || 100 }} / 100</span>
                  </div>
                </div>
              </div>

              <div class="vs-divider">VS</div>

              <div class="boss-side">
                <div class="battle-avatar boss" :class="`difficulty-${currentBoss?.difficulty}`">
                  <span>{{ currentBoss?.avatar }}</span>
                </div>
                <div class="battle-info">
                  <div class="battle-name">{{ currentBoss?.name }}</div>
                  <div class="hp-bar">
                    <div class="hp-fill boss-hp" :style="{ width: bossHpPercent + '%' }"></div>
                    <span class="hp-text">{{ currentBattle?.boss_hp_left || 0 }} / {{ currentBoss?.max_hp }}</span>
                  </div>
                </div>
              </div>
            </div>

            <div class="battle-actions" v-if="currentBattle?.status === 'active'">
              <el-button type="primary" size="large" @click="attack" :loading="attacking">
                <el-icon><Sword /></el-icon>
                发起攻击
              </el-button>
              <el-button @click="fleeBattle">
                <el-icon><Running /></el-icon>
                撤退
              </el-button>
            </div>

            <div class="battle-result" v-else>
              <div v-if="currentBattle?.status === 'victory'" class="result victory">
                <div class="result-icon">🎉</div>
                <h3>战斗胜利!</h3>
                <div class="result-rewards">
                  <p>获得奖励:</p>
                  <el-tag type="success" size="large">+{{ currentBoss?.reward_exp }} EXP</el-tag>
                  <el-tag type="warning" size="large">+{{ currentBoss?.reward_gold }} 💰</el-tag>
                </div>
                <el-button type="success" size="large" @click="claimReward" :loading="claiming">
                  领取奖励
                </el-button>
              </div>
              <div v-else class="result defeat">
                <div class="result-icon">💀</div>
                <h3>战斗失败</h3>
                <p>不要气馁，提升等级后再来挑战吧!</p>
                <el-button type="primary" @click="resetBattle">
                  返回Boss列表
                </el-button>
              </div>
            </div>

            <div class="battle-log">
              <h4>战斗日志</h4>
              <div class="log-list">
                <div v-for="(log, index) in battleLogs" :key="index" class="log-entry" :class="log.type">
                  {{ log.message }}
                </div>
                <div v-if="battleLogs.length === 0" class="log-empty">
                  点击「发起攻击」开始战斗!
                </div>
              </div>
            </div>
          </div>
        </el-card>
      </el-col>

      <el-col :span="8">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>📜 战斗历史</span>
            </div>
          </template>
          <div class="battle-history">
            <div v-for="battle in battleHistory" :key="battle.id" class="history-item">
              <div class="history-boss">
                <span>{{ battle.boss?.avatar }}</span>
                <span class="boss-name">{{ battle.boss?.name }}</span>
              </div>
              <el-tag :type="battle.status === 'victory' ? 'success' : 'danger'" size="small">
                {{ battle.status === 'victory' ? '胜利' : battle.status === 'defeat' ? '失败' : '进行中' }}
              </el-tag>
              <div class="history-time">{{ formatTime(battle.created_at) }}</div>
            </div>
            <el-empty v-if="battleHistory.length === 0" description="暂无战斗记录" />
          </div>
        </el-card>

        <el-card style="margin-top: 20px;">
          <template #header>
            <div class="card-header">
              <span>💡 战斗指南</span>
            </div>
          </template>
          <div class="battle-guide">
            <div class="guide-item">
              <span class="guide-icon">⚔️</span>
              <p>每次攻击造成随机伤害，基于你的等级和装备</p>
            </div>
            <div class="guide-item">
              <span class="guide-icon">🛡️</span>
              <p>Boss也会反击，注意保持生命值</p>
            </div>
            <div class="guide-item">
              <span class="guide-icon">🎁</span>
              <p>击败Boss获得丰厚的经验和金币奖励</p>
            </div>
            <div class="guide-item">
              <span class="guide-icon">📈</span>
              <p>等级越高，伤害越高，更容易击败Boss</p>
            </div>
            <div class="guide-item">
              <span class="guide-icon">🚀</span>
              <p>每次成功部署也会对Boss造成伤害</p>
            </div>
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
import { Sword, Running } from '@element-plus/icons-vue'

const player = ref(null)
const user = ref(null)
const bosses = ref([])
const currentBattle = ref(null)
const currentBoss = ref(null)
const battleLogs = ref([])
const battleHistory = ref([])
const attacking = ref(false)
const claiming = ref(false)

const playerHpPercent = computed(() => {
  if (!currentBattle.value) return 100
  return Math.max(0, currentBattle.value.player_hp_left || 0)
})

const bossHpPercent = computed(() => {
  if (!currentBattle.value || !currentBoss.value) return 100
  return Math.max(0, ((currentBattle.value.boss_hp_left || 0) / currentBoss.value.max_hp) * 100)
})

const getDifficultyType = (diff) => {
  const types = {
    easy: 'success',
    normal: 'info',
    hard: 'warning',
    legendary: 'danger'
  }
  return types[diff] || 'info'
}

const getDifficultyName = (diff) => {
  const names = {
    easy: '简单',
    normal: '普通',
    hard: '困难',
    legendary: '传说'
  }
  return names[diff] || '普通'
}

const formatTime = (time) => {
  const date = new Date(time)
  return date.toLocaleDateString() + ' ' + date.toLocaleTimeString()
}

const loadData = async () => {
  try {
    user.value = JSON.parse(localStorage.getItem('user') || '{}')
    player.value = await gameAPI.getPlayer()
    bosses.value = await gameAPI.getBosses()
    battleHistory.value = await gameAPI.getPlayerBattles()
  } catch (e) {
    console.error('加载数据失败', e)
  }
}

const startBattle = async (bossId) => {
  try {
    currentBattle.value = await gameAPI.startBossBattle(bossId)
    currentBoss.value = bosses.value.find(b => b.id === bossId)
    battleLogs.value = []
    addLog('system', `⚔️ 战斗开始! 你遇到了 ${currentBoss.value.name}!`)
  } catch (e) {
    ElMessage.error('开始战斗失败')
  }
}

const attack = async () => {
  if (attacking.value) return
  attacking.value = true

  try {
    const playerDamage = Math.floor(10 + (player.value?.level || 1) * 3 + Math.random() * 10)
    const result = await gameAPI.attackBoss(currentBattle.value.id, playerDamage)

    currentBattle.value = { ...currentBattle.value, ...result.battle }

    addLog('player', `⚔️ 你对 ${currentBoss.value.name} 造成了 ${playerDamage} 点伤害!`)

    if (result.result === 'victory') {
      addLog('system', `🎉 恭喜! 你击败了 ${currentBoss.value.name}!`)
    } else if (result.result === 'defeat') {
      addLog('enemy', `💀 ${currentBoss.value.name} 击败了你...`)
    } else {
      const bossDamage = Math.floor(currentBoss.value.attack * 0.8 + Math.random() * currentBoss.value.attack * 0.4)
      addLog('enemy', `💥 ${currentBoss.value.name} 对你造成了 ${bossDamage} 点伤害!`)
    }
  } catch (e) {
    ElMessage.error('攻击失败')
  } finally {
    attacking.value = false
  }
}

const claimReward = async () => {
  claiming.value = true
  try {
    await gameAPI.claimBossReward(currentBattle.value.id)
    ElMessage.success('奖励领取成功!')
    await loadData()
    resetBattle()
  } catch (e) {
    ElMessage.error('领取奖励失败')
  } finally {
    claiming.value = false
  }
}

const fleeBattle = () => {
  currentBattle.value = null
  currentBoss.value = null
  battleLogs.value = []
  ElMessage.info('已撤退')
}

const resetBattle = () => {
  currentBattle.value = null
  currentBoss.value = null
  battleLogs.value = []
}

const addLog = (type, message) => {
  battleLogs.value.unshift({ type, message, time: new Date() })
  if (battleLogs.value.length > 20) {
    battleLogs.value.pop()
  }
}

onMounted(() => {
  loadData()
})
</script>

<style scoped>
.boss-battle-page {
  padding: 0;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-weight: bold;
}

.boss-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.boss-card {
  display: flex;
  align-items: center;
  gap: 20px;
  padding: 20px;
  border-radius: 12px;
  background: linear-gradient(135deg, #f5f7fa 0%, #e4e7ed 100%);
  transition: all 0.3s;
}

.boss-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 8px 24px rgba(0,0,0,0.1);
}

.boss-card.difficulty-easy {
  background: linear-gradient(135deg, #f0f9eb 0%, #e1f3d8 100%);
}

.boss-card.difficulty-normal {
  background: linear-gradient(135deg, #ecf5ff 0%, #d9ecff 100%);
}

.boss-card.difficulty-hard {
  background: linear-gradient(135deg, #fdf6ec 0%, #faecd8 100%);
}

.boss-card.difficulty-legendary {
  background: linear-gradient(135deg, #fef0f0 0%, #fde2e2 100%);
}

.boss-avatar {
  position: relative;
  text-align: center;
}

.boss-avatar span {
  font-size: 64px;
  display: block;
}

.difficulty-tag {
  position: absolute;
  bottom: -8px;
  left: 50%;
  transform: translateX(-50%);
}

.boss-info {
  flex: 1;
}

.boss-info h3 {
  margin: 0 0 8px 0;
  font-size: 18px;
}

.boss-desc {
  margin: 0 0 12px 0;
  color: #606266;
  font-size: 13px;
}

.boss-stats {
  display: flex;
  gap: 20px;
  margin-bottom: 12px;
}

.boss-stats .stat {
  text-align: center;
}

.stat-label {
  display: block;
  font-size: 12px;
  color: #909399;
}

.stat-value {
  font-weight: bold;
  font-size: 14px;
}

.stat-value.hp { color: #f56c6c; }
.stat-value.atk { color: #e6a23c; }
.stat-value.def { color: #409eff; }

.boss-reward {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.boss-action {
  flex-shrink: 0;
}

.battle-arena {
  text-align: center;
}

.battle-header {
  margin-bottom: 30px;
}

.battle-header h2 {
  margin: 0 0 10px 0;
}

.battle-field {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 60px;
  margin-bottom: 30px;
}

.player-side, .boss-side {
  text-align: center;
}

.battle-avatar {
  width: 100px;
  height: 100px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 48px;
  margin: 0 auto 10px;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  box-shadow: 0 4px 16px rgba(102, 126, 234, 0.4);
}

.battle-avatar.boss.difficulty-easy {
  background: linear-gradient(135deg, #67c23a 0%, #85ce61 100%);
  box-shadow: 0 4px 16px rgba(103, 194, 58, 0.4);
}

.battle-avatar.boss.difficulty-normal {
  background: linear-gradient(135deg, #409eff 0%, #66b1ff 100%);
  box-shadow: 0 4px 16px rgba(64, 158, 255, 0.4);
}

.battle-avatar.boss.difficulty-hard {
  background: linear-gradient(135deg, #e6a23c 0%, #ebb563 100%);
  box-shadow: 0 4px 16px rgba(230, 162, 60, 0.4);
}

.battle-avatar.boss.difficulty-legendary {
  background: linear-gradient(135deg, #f56c6c 0%, #f78989 100%);
  box-shadow: 0 4px 16px rgba(245, 108, 108, 0.4);
}

.battle-name {
  font-weight: bold;
  margin-bottom: 8px;
}

.hp-bar {
  width: 150px;
  height: 16px;
  background: #e4e7ed;
  border-radius: 8px;
  overflow: hidden;
  position: relative;
}

.hp-fill {
  height: 100%;
  transition: width 0.3s;
}

.player-hp {
  background: linear-gradient(90deg, #67c23a 0%, #85ce61 100%);
}

.boss-hp {
  background: linear-gradient(90deg, #f56c6c 0%, #f78989 100%);
}

.hp-text {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  font-size: 11px;
  color: white;
  text-shadow: 0 1px 2px rgba(0,0,0,0.5);
}

.vs-divider {
  font-size: 32px;
  font-weight: bold;
  color: #909399;
}

.battle-actions {
  display: flex;
  gap: 16px;
  justify-content: center;
  margin-bottom: 30px;
}

.battle-result {
  margin-bottom: 30px;
}

.result {
  padding: 30px;
  border-radius: 12px;
}

.result.victory {
  background: linear-gradient(135deg, #f0f9eb 0%, #e1f3d8 100%);
}

.result.defeat {
  background: linear-gradient(135deg, #fef0f0 0%, #fde2e2 100%);
}

.result-icon {
  font-size: 64px;
  margin-bottom: 10px;
}

.result h3 {
  margin: 0 0 15px 0;
  font-size: 24px;
}

.result-rewards {
  margin-bottom: 20px;
}

.result-rewards p {
  margin: 0 0 10px 0;
}

.result-rewards .el-tag {
  margin: 0 5px;
}

.battle-log {
  text-align: left;
}

.battle-log h4 {
  margin: 0 0 12px 0;
}

.log-list {
  max-height: 200px;
  overflow-y: auto;
  background: #f5f7fa;
  border-radius: 8px;
  padding: 12px;
}

.log-entry {
  padding: 6px 0;
  font-size: 13px;
  border-bottom: 1px solid #e4e7ed;
}

.log-entry:last-child {
  border-bottom: none;
}

.log-entry.player {
  color: #409eff;
}

.log-entry.enemy {
  color: #f56c6c;
}

.log-entry.system {
  color: #909399;
}

.log-empty {
  text-align: center;
  color: #909399;
  padding: 20px;
}

.battle-history {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.history-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px;
  background: #f5f7fa;
  border-radius: 8px;
}

.history-boss {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
}

.history-boss span:first-child {
  font-size: 24px;
}

.boss-name {
  font-size: 13px;
}

.history-time {
  font-size: 11px;
  color: #909399;
}

.battle-guide {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.guide-item {
  display: flex;
  gap: 10px;
  align-items: flex-start;
}

.guide-icon {
  font-size: 20px;
  flex-shrink: 0;
}

.guide-item p {
  margin: 0;
  font-size: 13px;
  color: #606266;
  line-height: 1.5;
}
</style>
