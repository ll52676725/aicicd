/**
 * @file 应用入口文件
 * @description CI/CD 平台前端应用的入口文件，负责创建 Vue 应用实例，
 *              注册 Element Plus 组件库及图标，挂载路由，并将应用挂载到 DOM。
 */
import { createApp } from 'vue'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'
import App from './App.vue'
import router from './router'

const app = createApp(App)

// 全局注册 Element Plus 所有图标组件，便于在模板中直接使用图标名称
for (const [key, component] of Object.entries(ElementPlusIconsVue)) {
  app.component(key, component)
}

app.use(ElementPlus, { locale: undefined })
app.use(router)
app.mount('#app')
