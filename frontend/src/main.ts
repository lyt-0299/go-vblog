import { createApp } from 'vue'
import { createPinia } from 'pinia'
import '@arco-design/web-vue/dist/arco.css'
import App from './App.vue'
import router from './router/index.js'
import './styles.css'
import { permission } from './directives/permission.js'

const app = createApp(App)
// Pinia 只在应用入口注册一次；页面局部的加载和筛选状态仍留在 composable 中。
app.use(createPinia())
app.use(router)
// stage10 的权限指令继续注册在应用入口，与 Router、Pinia 共享同一应用实例。
app.directive('permission', permission)
app.mount('#app')
