import { createApp } from 'vue'
import '@arco-design/web-vue/dist/arco.css'
import App from './App.vue'
import router from './router/index.js'
import './styles.css'

createApp(App).use(router).mount('#app')
