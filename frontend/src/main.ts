import { createApp } from 'vue'
import { createPinia } from 'pinia'
import '@arco-design/web-vue/dist/arco.css'
import App from './App.vue'
import router from './router/index.js'
import './styles.css'

const app = createApp(App)
// Pinia 只在应用入口注册一次；页面局部的加载和筛选状态仍留在 composable 中。
app.use(createPinia())
app.use(router)
app.mount('#app')
