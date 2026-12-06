import { createApp } from 'vue'
import { setWorkerUrl } from 'maplibre-gl'
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url'
import App from './App.vue'
import './style.css'

// configuring the bundled worker before creating the first map
setWorkerUrl(workerUrl)

createApp(App).mount('#app')
