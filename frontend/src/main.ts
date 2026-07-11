import { createApp } from 'vue'
import { createPinia } from 'pinia'
import '@arco-design/web-vue/dist/arco.css'
import App from './App.vue'
import router from './router/index.js'
import './styles.css'

const app = createApp(App)
// Pinia is registered once at the application boundary; page-local loading/filter state remains in composables.
app.use(createPinia())
app.use(router)
app.mount('#app')
