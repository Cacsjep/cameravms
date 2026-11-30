<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { route } from './router'
import { api } from './api'
import { fail, refresh, store, watchClocks } from './store'
import Icon from './components/Icon.vue'
import ViewPage from './pages/ViewPage.vue'
import ConfigDevices from './pages/ConfigDevices.vue'
import ConfigViews from './pages/ConfigViews.vue'
import ConfigGeneral from './pages/ConfigGeneral.vue'
import ViewEdit from './pages/ViewEdit.vue'

// The role decides what configuration shows, so it is known before the first page is drawn.
onMounted(async () => {
  store.role = await api.role()
  await refresh().catch(fail)
  store.ready = true
  watchClocks()
})

const page = computed(() => {
  const [a, b, c, d, e] = route.value
  const key = route.value.join('/')
  if (a !== 'config') return { is: ViewPage, props: {}, key }
  if (b === 'views' && c) return { is: ViewEdit, props: { id: c }, key }
  if (b === 'views') return { is: ConfigViews, props: {}, key }
  if (b === 'general') return { is: ConfigGeneral, props: {}, key }
  // Device, rule and stream profile editors slide in beside the device list.
  let side: { kind: 'add' | 'device' | 'rule' | 'profile'; deviceId: string; ruleId: string } | null = null
  if (b === 'add') side = { kind: 'add', deviceId: '', ruleId: '' }
  else if (b === 'device' && c && d === 'edit') side = { kind: 'device', deviceId: c, ruleId: '' }
  else if (b === 'device' && c && d === 'rule' && e) side = { kind: 'rule', deviceId: c, ruleId: e }
  else if (b === 'device' && c && d === 'profile' && e) side = { kind: 'profile', deviceId: c, ruleId: e }
  return { is: ConfigDevices, props: { side }, key: 'devices' }
})
</script>

<template>
  <component :is="page.is" v-if="store.ready" v-bind="page.props" :key="page.key" />
  <Transition name="failure">
    <div v-if="store.failure" class="failure" role="alert"><Icon name="warn" />{{ store.failure }}</div>
  </Transition>
</template>

<style>
.failure {
  position: fixed; left: 50%; bottom: 76px; z-index: 120; transform: translateX(-50%); display: flex; align-items: flex-start; gap: 10px;
  max-width: min(520px, calc(100vw - 32px)); box-sizing: border-box; padding: 10px 16px; border-radius: 16px;
  background: var(--surface); color: var(--text); font-size: 13px; line-height: 1.4; box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5), 0 0 0 1px var(--sep);
}
.failure svg { flex: none; color: var(--orange); }
.failure-enter-active, .failure-leave-active { transition: opacity 0.2s, transform 0.2s; }
.failure-enter-from, .failure-leave-to { opacity: 0; transform: translate(-50%, 6px); }
</style>
