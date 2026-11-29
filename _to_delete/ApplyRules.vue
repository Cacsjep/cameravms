<script setup lang="ts">
import { computed, ref } from 'vue'
import { api } from '../api'
import { go } from '../router'
import { findChannel, refresh, rulesFor, store } from '../store'
import Icon from '../components/Icon.vue'

const props = defineProps<{ deviceId: string; channelId: string }>()

const tile = computed(() => findChannel(props.deviceId, props.channelId))
const target = computed(() => store.drafts[props.channelId] ?? tile.value?.channel.profile)

const key = (r: { name: string; detail: string }) => r.name + '|' + r.detail
const diff = computed(() => {
  if (!tile.value || !target.value) return { create: [], remove: [] }
  const before = rulesFor(tile.value.channel.applied)
  const after = rulesFor(target.value)
  return {
    create: after.filter((a) => !before.some((b) => key(b) === key(a))),
    remove: before.filter((b) => !after.some((a) => key(a) === key(b))),
  }
})

const busy = ref(false)
async function apply() {
  if (!target.value) return
  busy.value = true
  await api.applyProfile(props.deviceId, props.channelId, target.value)
  delete store.drafts[props.channelId]
  delete store.recordings[props.channelId]
  await refresh()
  go('config', 'devices')
}
</script>

<template>
  <div class="screen">
    <div class="panel">
      <main v-if="tile" class="narrow">
        <h1>Review Changes</h1>
        <template v-if="diff.create.length">
          <h2 class="cap">Create</h2>
          <div class="group">
            <div v-for="r in diff.create" :key="r.name" class="row two"><span class="grow">{{ r.name }}<span class="sub">{{ r.detail }}</span></span></div>
          </div>
        </template>
        <template v-if="diff.remove.length">
          <h2 class="cap">Remove</h2>
          <div class="group">
            <div v-for="r in diff.remove" :key="r.name" class="row two"><span class="grow del">{{ r.name }}<span class="sub">{{ r.detail }}</span></span></div>
          </div>
        </template>
        <template v-if="tile.device.foreignRules.length">
          <h2 class="cap">Not touched</h2>
          <div class="group dim">
            <div v-for="r in tile.device.foreignRules" :key="r" class="row">{{ r }}</div>
          </div>
        </template>
      </main>
    </div>
    <div class="notch tl">
      <button class="pill" @click="go('config', 'device', deviceId, channelId)"><Icon name="back" />{{ tile?.channel.name ?? 'Back' }}</button>
    </div>
    <div class="notch bc">
      <button class="pill primary" :disabled="busy || (!diff.create.length && !diff.remove.length)" @click="apply">{{ busy ? 'Applying…' : 'Apply to Camera' }}</button>
    </div>
  </div>
</template>
