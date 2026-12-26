import { createApp } from 'vue'
import App from './App.vue'
import './settings.js'
import { start } from './state.js'
import './styles.css'

start()
createApp(App).mount('#app')
