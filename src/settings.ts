import { reactive, watchEffect } from 'vue'

// Per-browser appearance settings. They are personal, so they stay in this browser and not on the camera.
export interface Settings {
  theme: 'dark' | 'light'
  /** fit keeps the picture's aspect ratio inside the pane; fill covers the pane and crops. */
  fit: 'fit' | 'fill'
}

const KEY = 'microvms.settings'
const defaults: Settings = { theme: 'dark', fit: 'fill' }

function load(): Settings {
  try {
    return { ...defaults, ...JSON.parse(localStorage.getItem(KEY) ?? '{}') }
  } catch {
    return { ...defaults }
  }
}

export const settings = reactive<Settings>(load())

watchEffect(() => {
  document.documentElement.dataset.theme = settings.theme
  try {
    localStorage.setItem(KEY, JSON.stringify(settings))
  } catch {
    // Storage can be unavailable (private mode); the setting then lasts for this visit only.
  }
})
