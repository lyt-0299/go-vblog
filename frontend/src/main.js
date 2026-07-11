import { createApp } from 'vue'
import '@arco-design/web-vue/dist/arco.css'
import App from './App.vue'
import router from './router/index.js'
import './styles.css'
import { permission } from './directives/permission.js'

createApp(App).use(router).directive('permission', permission).mount('#app')
