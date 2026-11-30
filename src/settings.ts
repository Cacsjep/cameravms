import { reactive, watchEffect } from 'vue'

// Per-browser appearance settings. They are personal, so they stay in this browser and not on the camera.
export interface Settings {
  theme: 'dark' | 'light'
  /** fit keeps the picture's aspect ratio inside the pane; fill covers the pane and crops. */
  fit: 'fit' | 'fill'
  /** Show stream details (resolution, frame rate, codec, bitrate) over every video. */
  diagnostics: boolean
  /** Per camera channel: sound on, and the stream profile live view asks for ('' = camera default). */
  tiles: Record<string, { audio?: boolean; profile?: string }>
}

// Its own key: other apps on the same camera share this origin (Micro VMS used 'microvms.settings').
const KEY = 'nave.settings'
const defaults: Settings = { theme: 'dark', fit: 'fill', diagnostics: false, tiles: {} }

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
