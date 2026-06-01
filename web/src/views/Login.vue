<!--
  @file 登录页面 Login.vue
  @description CI/CD 平台的登录页面，包含用户名和密码输入框，
               支持表单验证、回车提交，登录成功后将 Token 和用户信息存入 localStorage。
-->
<template>
  <div class="login-container">
    <!-- 登录卡片 -->
    <el-card class="login-card">
      <template #header>
        <!-- 登录卡片头部：平台 Logo、名称、副标题 -->
        <div class="login-header">
          <el-icon class="logo-icon"><Operation /></el-icon>
          <h2>CI/CD 平台</h2>
          <p>持续集成 / 持续部署</p>
        </div>
      </template>

      <!-- 登录表单：用户名 + 密码 -->
      <el-form :model="form" :rules="rules" ref="formRef" @submit.prevent>
        <el-form-item prop="username">
          <el-input
            v-model="form.username"
            placeholder="请输入用户名"
            size="large"
            :prefix-icon="User"
          />
        </el-form-item>
        <el-form-item prop="password">
          <el-input
            v-model="form.password"
            type="password"
            placeholder="请输入密码"
            size="large"
            :prefix-icon="Lock"
            show-password
            @keyup.enter="handleLogin"
          />
        </el-form-item>
        <el-form-item>
          <!-- 登录按钮 -->
          <el-button type="primary" size="large" :loading="loading" @click="handleLogin" style="width: 100%">
            登 录
          </el-button>
        </el-form-item>
      </el-form>

      <!-- 默认账号提示 -->
      <div class="default-tip">
        <el-text type="info">默认账号: admin / admin123</el-text>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { User, Lock } from '@element-plus/icons-vue'
import { authAPI } from '../api'

const router = useRouter()
/** @type {import('vue').Ref} 表单组件引用，用于调用 validate 方法 */
const formRef = ref()
/** @type {import('vue').Ref<boolean>} 登录按钮加载状态 */
const loading = ref(false)

/** 登录表单数据 */
const form = reactive({
  username: 'admin',
  password: 'admin123'
})

/** 表单验证规则 */
const rules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }]
}

/**
 * 处理登录操作
 * @description 验证表单后调用登录接口，成功后将 Token 和用户信息持久化到 localStorage，
 *              并跳转至首页
 */
const handleLogin = async () => {
  try {
    await formRef.value.validate()
    loading.value = true
    const result = await authAPI.login(form)
    // 持久化登录凭证
    localStorage.setItem('token', result.token)
    localStorage.setItem('user', JSON.stringify(result.user_info))
    ElMessage.success('登录成功')
    router.push('/')
  } catch (e) {
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login-container {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
}

.login-card {
  width: 420px;
  border-radius: 12px;
  box-shadow: 0 10px 40px rgba(0, 0, 0, 0.2);
}

.login-header {
  text-align: center;
  padding: 10px 0;
}

.logo-icon {
  font-size: 48px;
  color: #409eff;
  margin-bottom: 10px;
}

.login-header h2 {
  margin: 10px 0 5px;
  color: #333;
}

.login-header p {
  margin: 0;
  color: #999;
  font-size: 14px;
}

.default-tip {
  text-align: center;
  margin-top: 10px;
}
</style>
