<!--
  @file 根组件 App.vue
  @description CI/CD 平台的根组件，作为路由视图的容器，
               并定义全局样式（重置默认边距、字体、背景色等）。
-->
<template>
  <!-- 路由视图出口，根据当前路由渲染对应的页面组件 -->
  <router-view />
</template>

<script setup>
</script>

<style>
/* 全局样式重置：消除默认外边距和内边距，统一盒模型 */
* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

/* 全局字体与背景色设置 */
body {
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
  background: #f0f2f5;
}

/* 确保应用容器至少占满整个视口高度 */
#app {
  min-height: 100vh;
}
</style>
