<!--
  @file 主布局组件 MainLayout.vue
  @description CI/CD 平台的主布局组件，采用左右结构：
               左侧为深色侧边栏导航菜单，右侧为顶部导航栏 + 内容区域。
               顶部导航栏包含面包屑和用户下拉菜单（个人信息、修改密码、退出登录）。
-->
<template>
  <el-container class="layout">
    <!-- 侧边栏导航区域 -->
    <el-aside width="220px" class="aside">
      <!-- 平台 Logo 与名称 -->
      <div class="logo">
        <el-icon><Operation /></el-icon>
        <span>CI/CD 平台</span>
      </div>
      <!-- 导航菜单：根据当前路由路径高亮对应菜单项，点击菜单项自动路由跳转 -->
      <el-menu
        :default-active="$route.path"
        router
        background-color="#001529"
        text-color="#fff"
        active-text-color="#409eff"
      >
        <el-menu-item index="/dashboard">
          <el-icon><DataAnalysis /></el-icon>
          <span>仪表盘</span>
        </el-menu-item>
        <el-menu-item index="/projects">
          <el-icon><Folder /></el-icon>
          <span>项目管理</span>
        </el-menu-item>
        <el-menu-item index="/pipelines">
          <el-icon><List /></el-icon>
          <span>流水线</span>
        </el-menu-item>
        <el-menu-item index="/builds">
          <el-icon><Tools /></el-icon>
          <span>构建记录</span>
        </el-menu-item>
        <el-menu-item index="/deploys">
          <el-icon><Upload /></el-icon>
          <span>部署记录</span>
        </el-menu-item>
        <el-menu-item index="/jars">
          <el-icon><Box /></el-icon>
          <span>Jar包部署</span>
        </el-menu-item>
        <el-menu-item index="/servers">
          <el-icon><Monitor /></el-icon>
          <span>服务器管理</span>
        </el-menu-item>
        <el-menu-item index="/middlewares">
          <el-icon><Setting /></el-icon>
          <span>中间件管理</span>
        </el-menu-item>
        <el-sub-menu index="game">
          <template #title>
            <el-icon><Trophy /></el-icon>
            <span>代码王国</span>
          </template>
          <el-menu-item index="/adventure">
            <el-icon><User /></el-icon>
            <span>个人冒险</span>
          </el-menu-item>
          <el-menu-item index="/quests">
            <el-icon><List /></el-icon>
            <span>任务大厅</span>
          </el-menu-item>
          <el-menu-item index="/boss">
            <el-icon><Sword /></el-icon>
            <span>Boss战场</span>
          </el-menu-item>
          <el-menu-item index="/inventory">
            <el-icon><Box /></el-icon>
            <span>装备背包</span>
          </el-menu-item>
        </el-sub-menu>
      </el-menu>
    </el-aside>

    <el-container>
      <!-- 顶部导航栏 -->
      <el-header class="header">
        <!-- 面包屑导航，显示当前页面标题 -->
        <div class="breadcrumb">
          <el-breadcrumb separator="/">
            <el-breadcrumb-item>{{ $route.meta.title || '首页' }}</el-breadcrumb-item>
          </el-breadcrumb>
        </div>
        <!-- 用户信息下拉菜单 -->
        <div class="user-info">
          <el-dropdown @command="handleCommand">
            <span class="user-name">
              <el-icon><User /></el-icon>
              {{ user?.nickname || user?.username }}
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="profile">个人信息</el-dropdown-item>
                <el-dropdown-item command="password">修改密码</el-dropdown-item>
                <el-dropdown-item command="logout" divided>退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>

      <!-- 主内容区域，渲染子路由页面 -->
      <el-main class="main">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { authAPI } from '../api'
import {
  Operation, DataAnalysis, Folder, List, Tools, Upload, Box, Monitor, Setting,
  User, Trophy, Sword
} from '@element-plus/icons-vue'

const router = useRouter()
/** @type {import('vue').Ref<Object|null>} 当前登录用户信息 */
const user = ref(null)

/**
 * 组件挂载时加载用户信息
 * @description 优先从 localStorage 读取缓存的用户信息，
 *              若缓存无效则调用接口获取并更新缓存
 */
onMounted(async () => {
  try {
    user.value = JSON.parse(localStorage.getItem('user') || '{}')
    if (!user.value?.id) {
      user.value = await authAPI.profile()
      localStorage.setItem('user', JSON.stringify(user.value))
    }
  } catch (e) {}
})

/**
 * 处理用户下拉菜单命令
 * @param {string} cmd - 菜单命令标识：'logout' | 'password' | 'profile'
 */
const handleCommand = async (cmd) => {
  if (cmd === 'logout') {
    // 退出登录：确认后清除凭证并跳转
    try {
      await ElMessageBox.confirm('确定要退出登录吗?', '提示', { type: 'warning' })
      localStorage.removeItem('token')
      localStorage.removeItem('user')
      router.push('/login')
      ElMessage.success('已退出登录')
    } catch (e) {}
  } else if (cmd === 'password') {
    // 修改密码：弹出输入框要求输入至少6位新密码
    const { value: form } = await ElMessageBox.prompt('请输入新密码 (至少6位)', '修改密码', {
      inputType: 'password',
      inputPattern: /.{6,}/,
      inputErrorMessage: '密码至少6位'
    })
    try {
      await authAPI.changePassword({ old_password: '', new_password: form })
      ElMessage.success('密码修改成功')
    } catch (e) {}
  }
}
</script>

<style scoped>
.layout {
  height: 100vh;
}

.aside {
  background: #001529;
  overflow-y: auto;
  overflow-x: hidden;
}

.logo {
  height: 64px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-size: 18px;
  font-weight: bold;
  gap: 8px;
}

.header {
  background: #fff;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 24px;
  border-bottom: 1px solid #e8e8e8;
}

.user-name {
  display: flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  color: #666;
}

.main {
  padding: 24px;
  overflow-y: auto;
}

.el-menu {
  border-right: none;
}
</style>
