<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { api, type StreamProfile } from '../api'
import { go, route } from '../router'
import { refresh, store, fail } from '../store'
import { maxLength, required, useValidation } from '../validate'
import Field from '../components/Field.vue'
import Icon from '../components/Icon.vue'
import SelectBox from '../components/SelectBox.vue'

// New stream profile on a camera. Opened from the rule editor and returns to it.
const props = defineProps<{ deviceId: string; ruleId: string }>()

const device = computed(() => store.devices.find((d) => d.id === props.deviceId))
const profile = reactive<StreamProfile>({ name: '', codec: 'H.264', resolution: '1920×1080', fps: 15 })
const busy = ref(false)

const v = useValidation({
  name: () => {
    const n = profile.name.trim()
    return (
      required(n, 'Name') || maxLength(n, 32, 'Name')
      || (/^[\w -]+$/.test(n) ? '' : 'A profile name can only contain letters, digits, spaces, hyphens and underscores')
      || (device.value?.streamProfiles.some((p) => p.name.toLowerCase() === n.toLowerCase()) ? `This camera already has a profile named ${n}` : '')
    )
  },
})

const back = () => go('config', 'device', props.deviceId, 'rule', props.ruleId)

// The rule kept in store.ruleDraft is only for the way back to it. Left any other way (panel closed,
// another device, Done), it is dropped so it does not reappear in a later rule editor.
onBeforeUnmount(() => {
  const [, b, c, d, e] = route.value
  if (!(b === 'device' && c === props.deviceId && d === 'rule' && e === props.ruleId)) store.ruleDraft = null
})

async function create() {
  if (!v.valid.value) return v.touchAll()
  busy.value = true
  try {
    const name = profile.name.trim()
    await api.createStreamProfile(props.deviceId, { ...profile, name })
    const kept = store.ruleDraft
    await refresh()
    if (kept) kept.rule.streamProfile = name
    store.ruleDraft = kept
    back()
  } catch (e) {
    fail(e)
    busy.value = false
  }
}
</script>

<template>
  <div class="pane">
    <div class="panel">
      <main v-if="device">
        <button class="pill small back" @click="back"><Icon name="back" />Rule</button>
        <div class="group">
          <Field v-model="profile.name" label="Name" icon="name" :error="v.shown('name')" @blur="v.touch('name')" />
        </div>
        <div class="group">
          <div class="row">
            <span class="grow">Video codec</span>
            <span class="pocket fill"><SelectBox v-model="profile.codec" :options="['H.264', 'H.265']" label="Video codec" /></span>
          </div>
          <div class="row">
            <span class="grow">Resolution</span>
            <span class="pocket fill"><SelectBox v-model="profile.resolution" :options="['3840×2160', '1920×1080', '1280×720', '640×360']" label="Resolution" /></span>
          </div>
          <div class="row">
            <span class="grow">Frame rate</span>
            <span class="pocket fill"><SelectBox v-model="profile.fps" :options="[5, 10, 15, 25, 30]" label="Frame rate" /></span>
          </div>
        </div>
      </main>
    </div>
    <div class="notch bc"><button class="pill primary" :disabled="busy || !v.valid.value" @click="create">{{ busy ? 'Creating…' : 'Create' }}</button></div>
  </div>
</template>
