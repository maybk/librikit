import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './styles/index.css'
import App from './App.vue'
import { i18n } from './lib/i18n'
import { router } from './router'

const app = createApp(App).use(createPinia()).use(router).use(i18n)

void router.isReady().then(() => {
  app.mount('#app')
})
