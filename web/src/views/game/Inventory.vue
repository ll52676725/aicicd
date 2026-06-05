<template>
  <div class="inventory-page">
    <el-row :gutter="20">
      <el-col :span="16">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>🎒 我的背包</span>
              <el-tag type="warning">💰 {{ player?.gold || 0 }} 金币</el-tag>
            </div>
          </template>

          <el-tabs v-model="activeTab">
            <el-tab-pane label="消耗品" name="consumable">
              <div class="item-grid">
                <div
                  v-for="item in consumableItems"
                  :key="item.id"
                  class="item-card"
                  :class="`rarity-${item.item?.rarity}`"
                >
                  <div class="item-icon">{{ item.item?.icon }}</div>
                  <div class="item-info">
                    <div class="item-name">{{ item.item?.name }}</div>
                    <div class="item-desc">{{ item.item?.description }}</div>
                    <div class="item-quantity">数量: {{ item.quantity }}</div>
                  </div>
                  <div class="item-action">
                    <el-button
                      type="primary"
                      size="small"
                      @click="useItem(item.id)"
                      :disabled="item.quantity <= 0"
                    >
                      使用
                    </el-button>
                  </div>
                </div>
                <el-empty v-if="consumableItems.length === 0" description="暂无消耗品" />
              </div>
            </el-tab-pane>

            <el-tab-pane label="装备" name="equipment">
              <div class="item-grid">
                <div
                  v-for="item in equipmentItems"
                  :key="item.id"
                  class="item-card"
                  :class="`rarity-${item.item?.rarity}`"
                >
                  <div class="item-icon">{{ item.item?.icon }}</div>
                  <div class="item-info">
                    <div class="item-name">
                      {{ item.item?.name }}
                      <el-tag size="small" type="info">{{ item.item?.slot }}</el-tag>
                    </div>
                    <div class="item-desc">{{ item.item?.description }}</div>
                    <div class="item-stats" v-if="item.item?.stats">
                      <span v-for="(value, key) in parseStats(item.item?.stats)" :key="key">
                        {{ getStatName(key) }}: +{{ value }}
                      </span>
                    </div>
                  </div>
                  <div class="item-action">
                    <el-button
                      :type="item.equipped ? 'success' : 'primary'"
                      size="small"
                      @click="toggleEquip(item)"
                    >
                      {{ item.equipped ? '已装备' : '装备' }}
                    </el-button>
                  </div>
                </div>
                <el-empty v-if="equipmentItems.length === 0" description="暂无装备" />
              </div>
            </el-tab-pane>
          </el-tabs>
        </el-card>
      </el-col>

      <el-col :span="8">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>🏪 道具商店</span>
            </div>
          </template>
          <div class="shop-list">
            <div
              v-for="item in shopItems"
              :key="item.id"
              class="shop-item"
              :class="`rarity-${item.rarity}`"
            >
              <div class="shop-icon">{{ item.icon }}</div>
              <div class="shop-info">
                <div class="shop-name">{{ item.name }}</div>
                <div class="shop-desc">{{ item.description }}</div>
                <div class="shop-price">
                  <span class="price">💰 {{ item.price }}</span>
                </div>
              </div>
              <div class="shop-action">
                <el-button
                  type="primary"
                  size="small"
                  @click="buyItem(item.id)"
                  :disabled="(player?.gold || 0) < item.price"
                >
                  购买
                </el-button>
              </div>
            </div>
            <el-empty v-if="shopItems.length === 0" description="商店暂无商品" />
          </div>
        </el-card>

        <el-card style="margin-top: 20px;">
          <template #header>
            <div class="card-header">
              <span>📊 当前属性</span>
            </div>
          </template>
          <div class="stats-display">
            <div class="stat-row">
              <span class="stat-label">⚔️ 攻击力</span>
              <span class="stat-value">{{ currentStats.attack }}</span>
            </div>
            <div class="stat-row">
              <span class="stat-label">🛡️ 防御力</span>
              <span class="stat-value">{{ currentStats.defense }}</span>
            </div>
            <div class="stat-row">
              <span class="stat-label">❤️ 最大生命</span>
              <span class="stat-value">{{ currentStats.max_hp }}</span>
            </div>
            <div class="stat-row">
              <span class="stat-label">⚡ 构建速度</span>
              <span class="stat-value">+{{ (currentStats.build_speed * 100).toFixed(0) }}%</span>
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

const player = ref(null)
const inventory = ref([])
const allItems = ref([])
const activeTab = ref('consumable')

const consumableItems = computed(() => {
  return inventory.value.filter(i => i.item?.type === 'consumable')
})

const equipmentItems = computed(() => {
  return inventory.value.filter(i => i.item?.type === 'equipment')
})

const shopItems = computed(() => {
  return allItems.value.filter(i => i.can_buy)
})

const currentStats = computed(() => {
  const base = { attack: 10, defense: 5, max_hp: 100, build_speed: 0 }

  equipmentItems.value.forEach(item => {
    if (item.equipped && item.item?.stats) {
      const stats = parseStats(item.item.stats)
      Object.keys(stats).forEach(key => {
        if (base[key] !== undefined) {
          base[key] += stats[key]
        }
      })
    }
  })

  return base
})

const parseStats = (statsStr) => {
  try {
    return JSON.parse(statsStr)
  } catch {
    return {}
  }
}

const getStatName = (key) => {
  const names = {
    attack: '攻击',
    defense: '防御',
    max_hp: '生命',
    build_speed: '构建速度'
  }
  return names[key] || key
}

const loadData = async () => {
  try {
    player.value = await gameAPI.getPlayer()
    inventory.value = await gameAPI.getInventory()
    allItems.value = await gameAPI.getItems()
  } catch (e) {
    console.error('加载数据失败', e)
  }
}

const useItem = async (itemId) => {
  try {
    const result = await gameAPI.useItem(itemId)
    ElMessage.success('道具使用成功!')
    await loadData()
  } catch (e) {
    ElMessage.error('使用失败')
  }
}

const toggleEquip = (item) => {
  const idx = inventory.value.findIndex(i => i.id === item.id)
  if (idx >= 0) {
    inventory.value[idx].equipped = !inventory.value[idx].equipped
    ElMessage.success(inventory.value[idx].equipped ? '已装备' : '已卸下')
  }
}

const buyItem = async (itemId) => {
  try {
    await gameAPI.buyItem(itemId)
    ElMessage.success('购买成功!')
    await loadData()
  } catch (e) {
    ElMessage.error('购买失败: ' + (e.message || '金币不足'))
  }
}

onMounted(() => {
  loadData()
})
</script>

<style scoped>
.inventory-page {
  padding: 0;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-weight: bold;
}

.item-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}

.item-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px;
  background: #f5f7fa;
  border-radius: 12px;
  transition: all 0.3s;
}

.item-card.rarity-common {
  background: linear-gradient(135deg, #f5f7fa 0%, #e4e7ed 100%);
}

.item-card.rarity-uncommon {
  background: linear-gradient(135deg, #f0f9eb 0%, #e1f3d8 100%);
}

.item-card.rarity-rare {
  background: linear-gradient(135deg, #ecf5ff 0%, #d9ecff 100%);
}

.item-card.rarity-epic {
  background: linear-gradient(135deg, #f5f0ff 0%, #e1d5f3 100%);
}

.item-card.rarity-legendary {
  background: linear-gradient(135deg, #fdf6ec 0%, #faecd8 100%);
}

.item-icon {
  font-size: 40px;
  flex-shrink: 0;
}

.item-info {
  flex: 1;
  min-width: 0;
}

.item-name {
  font-weight: bold;
  margin-bottom: 4px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.item-desc {
  font-size: 12px;
  color: #606266;
  margin-bottom: 6px;
}

.item-quantity {
  font-size: 12px;
  color: #909399;
}

.item-stats {
  display: flex;
  gap: 10px;
  font-size: 12px;
  color: #409eff;
}

.item-action {
  flex-shrink: 0;
}

.shop-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.shop-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border-radius: 8px;
  transition: all 0.3s;
}

.shop-item.rarity-common {
  background: #f5f7fa;
}

.shop-item.rarity-uncommon {
  background: #f0f9eb;
}

.shop-item.rarity-rare {
  background: #ecf5ff;
}

.shop-item.rarity-epic {
  background: #f5f0ff;
}

.shop-item.rarity-legendary {
  background: #fdf6ec;
}

.shop-icon {
  font-size: 32px;
  flex-shrink: 0;
}

.shop-info {
  flex: 1;
  min-width: 0;
}

.shop-name {
  font-weight: bold;
  font-size: 14px;
  margin-bottom: 2px;
}

.shop-desc {
  font-size: 12px;
  color: #606266;
  margin-bottom: 4px;
}

.shop-price {
  font-size: 13px;
}

.price {
  font-weight: bold;
  color: #e6a23c;
}

.shop-action {
  flex-shrink: 0;
}

.stats-display {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.stat-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px;
  background: #f5f7fa;
  border-radius: 8px;
}

.stat-label {
  font-size: 14px;
}

.stat-value {
  font-weight: bold;
  font-size: 16px;
  color: #409eff;
}
</style>
