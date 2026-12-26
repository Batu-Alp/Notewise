import { createApp } from 'vue'
import App from './App.vue'
import { start } from './state.js'
import './styles.css'

start()
createApp(App).mount('#app')
