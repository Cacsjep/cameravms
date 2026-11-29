<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import type { Mode, Profile } from '../api'
import { go } from '../router'
import { findChannel, modeLabel, sameProfile, store } from '../store'
import Icon from '../components/Icon.vue'

const props = defineProps<{ deviceId: string; channelId: string }>()

const device = computed(() => store.devices.find((d) => d.id === props.deviceId))
const channelId = ref(props.channelId || device.value?.channels[0]?.id || '')
const tile = computed(() => findChannel(props.deviceId, channelId.value))

const draft = reactive<Profile>({} as Profile)
watch(
  channelId,
  (id) => {
    const t = findChannel(props.deviceId, id)
    if (t) Object.assign(draft, JSON.parse(JSON.stringify(store.drafts[id] ?? t.channel.profile)))
  },
  { immediate: true },
)

const modes: Mode[] = ['off', 'continuous', 'motion', 'analytics', 'scheduled']
const triggered = computed(() => draft.mode === 'motion' || draft.mode === 'analytics')
const changed = computed(() => !!tile.value && !sameProfile(draft, tile.value.channel.applied))

function review() {
  store.drafts[channelId.value] = JSON.parse(JSON.stringify(draft))
  go('config', 'device', props.deviceId, channelId.value, 'review')
}
</script>

<template>
  <div class="screen">
    <div class="panel">
      <main v-if="device && tile" class="narrow">
        <h1>{{ device.name }}</h1>
        <div v-if="device.channels.length > 1" class="group">
          <label class="row">Channel
            <select v-model="channelId">
              <option v-for="c in device.channels" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </label>
        </div>
        <div class="modes" role="group" aria-label="Recording mode">
          <button v-for="m in modes" :key="m" :class="{ on: draft.mode === m }" @click="draft.mode = m">{{ modeLabel[m] }}</button>
        </div>
        <template v-if="draft.mode !== 'off'">
          <div v-if="draft.mode !== 'continuous'" class="group">
            <label v-if="draft.mode === 'analytics'" class="row">Scenario
              <select v-model="draft.scenario"><option v-for="s in device.scenarios" :key="s">{{ s }}</option></select>
            </label>
            <label v-if="draft.mode === 'scheduled'" class="row">Schedule
              <select v-model="draft.schedule">
                <option>Always</option><option>Weekdays 06:00–20:00</option><option>Nights 20:00–06:00</option><option>Weekends</option>
              </select>
            </label>
            <template v-if="triggered">
              <label class="row">Seconds before<input v-model.number="draft.pre" type="number" min="0" max="30" /></label>
              <label class="row">Seconds after<input v-model.number="draft.post" type="number" min="0" max="300" /></label>
            </template>
          </div>
          <div class="group">
            <label class="row">Resolution
              <select v-model="draft.resolution"><option>3840×2160</option><option>1920×1080</option><option>1280×720</option><option>640×360</option></select>
            </label>
            <label class="row">Frames per second
              <select v-model.number="draft.fps"><option :value="5">5</option><option :value="10">10</option><option :value="15">15</option><option :value="25">25</option><option :value="30">30</option></select>
            </label>
          </div>
          <div class="group">
            <label class="row">Storage
              <select v-model="draft.disk"><option>SD card</option><option>Network share</option></select>
            </label>
            <label class="row">Keep for days<input v-model.number="draft.retentionDays" type="number" min="1" max="365" /></label>
          </div>
        </template>
      </main>
    </div>
    <div class="notch tl"><button class="pill" @click="go('config', 'devices')"><Icon name="back" />Devices</button></div>
    <div v-if="changed" class="notch bc"><button class="pill primary" @click="review">Review</button></div>
  </div>
</template>
