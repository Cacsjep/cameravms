<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { api, type Rule } from '../api'
import { go } from '../router'
import { channelLabel, conditionOf, refresh, store, usable, fail } from '../store'
import { maxLength, required, useValidation, wholeNumber } from '../validate'
import Field from '../components/Field.vue'
import Icon from '../components/Icon.vue'
import SelectBox from '../components/SelectBox.vue'
import TriggerPicker from '../components/TriggerPicker.vue'

// One recording rule on one camera. Saving writes it to the camera.
const props = defineProps<{ deviceId: string; ruleId: string }>()

const device = computed(() => store.devices.find((d) => d.id === props.deviceId))
const toDevice = () => go('config', 'device', props.deviceId, 'edit')

function initial(): Rule {
  const d = device.value!
  const kept = store.ruleDraft
  if (kept && kept.deviceId === props.deviceId && (kept.rule.id || 'new') === props.ruleId) return kept.rule
  const existing = d.rules.find((r) => r.id === props.ruleId)
  if (existing) return JSON.parse(JSON.stringify(existing))
  return {
    id: '', name: '', enabled: true, condition: d.conditions[0]?.id ?? '', action: 'record',
    storage: d.disks.find(usable)?.name ?? '', channel: d.channels[0]?.id ?? d.id + '/1', streamProfile: '', prebuffer: 3, postbuffer: 8,
  }
}

// A rule that no longer exists on the camera opens as a new one (id ''): saving creates it again.
const rule = reactive<Rule>(device.value ? initial() : ({} as Rule))
store.ruleDraft = null
const busy = ref(false)
const armed = ref(false)
// The events to pick from: read with the device, replaced by the camera's current list when the trigger
// dialog opens. The chosen trigger keeps a readable name even when the camera no longer lists it.
const conds = ref(device.value?.conditions ?? [])
const trigger = computed(() => {
  if (!device.value || !rule.condition) return undefined
  return conds.value.find((c) => c.id === rule.condition) ?? conditionOf(device.value, rule.condition)
})
// "While active" needs an event with an on/off state; a pulse or a plate read can only start a recording.
const actions = computed(() => [
  { value: 'record' as const, label: 'Record video' },
  ...(trigger.value?.stateful === false ? [] : [{ value: 'record-while-active' as const, label: 'Record video while the rule is active' }]),
])
watch(trigger, (t) => {
  if (t && !t.stateful && rule.action === 'record-while-active') rule.action = 'record'
})

const v = useValidation({
  name: () => required(rule.name ?? '', 'Name') || maxLength(rule.name ?? '', 64, 'Name'),
  condition: () => {
    if (!conds.value.length) return 'This camera offers no event to trigger a rule'
    if (!rule.condition) return 'Pick the event that triggers the rule'
    return conds.value.some((c) => c.id === rule.condition) ? '' : 'The camera no longer offers this event. Pick another one'
  },
  storage: () => {
    const disk = device.value?.disks.find((x) => x.name === rule.storage)
    if (!rule.storage) return 'This camera has no usable storage, so a rule cannot record yet'
    return disk && usable(disk) ? '' : 'This storage cannot be used right now. Pick another one'
  },
  prebuffer: () => wholeNumber(rule.prebuffer, 0, 30, 'Prebuffer'),
  postbuffer: () => (rule.action === 'record' ? wholeNumber(rule.postbuffer, 0, 600, 'Postbuffer') : ''),
})

function newProfile() {
  store.ruleDraft = { deviceId: props.deviceId, rule: JSON.parse(JSON.stringify(rule)) }
  go('config', 'device', props.deviceId, 'profile', rule.id || 'new')
}

async function save() {
  if (!v.valid.value) return v.touchAll()
  busy.value = true
  try {
    await api.saveRule(props.deviceId, { ...rule, name: rule.name.trim(), postbuffer: rule.action === 'record' ? rule.postbuffer : 0 })
    await refresh()
    toDevice()
  } catch (e) {
    fail(e)
    busy.value = false
  }
}

// Delete asks once more: the first press arms the button, the second deletes.
async function remove() {
  if (!armed.value) {
    armed.value = true
    setTimeout(() => (armed.value = false), 3000)
    return
  }
  busy.value = true
  try {
    await api.deleteRule(props.deviceId, rule.id)
    await refresh()
    toDevice()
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
        <button class="pill small back" @click="toDevice"><Icon name="back" />{{ device.name }}</button>
        <div class="group">
          <Field v-model="rule.name" label="Name" icon="name" :error="v.shown('name')" @blur="v.touch('name')" />
          <div class="row">
            <span class="grow">Rule</span>
            <span class="pocket">
              <span class="seg mini" role="group" aria-label="Use this rule">
                <button :class="{ on: rule.enabled }" @click="rule.enabled = true">On</button>
                <button :class="{ on: !rule.enabled }" @click="rule.enabled = false">Off</button>
              </span>
            </span>
          </div>
        </div>
        <h2 class="cap">Condition</h2>
        <div class="group">
          <div class="field">
            <div class="row" :class="{ bad: !!v.shown('condition') }">
              <span class="grow">Trigger</span>
              <span class="pocket fill"><TriggerPicker v-model="rule.condition" :device-id="deviceId" :conditions="conds" :current="trigger" @loaded="(list) => (conds = list)" /></span>
            </div>
            <p v-if="v.shown('condition')" class="err" role="alert">{{ v.shown('condition') }}</p>
          </div>
        </div>
        <h2 class="cap">Action</h2>
        <div class="group">
          <div class="row">
            <span class="grow">Action</span>
            <span class="pocket fill"><SelectBox v-model="rule.action" :options="actions" label="Action" /></span>
          </div>
          <div class="field">
            <div class="row" :class="{ bad: !!v.shown('storage') }">
              <span class="grow">Storage</span>
              <span class="pocket fill"><SelectBox v-model="rule.storage" :options="device.disks.filter((x) => usable(x) || x.name === rule.storage).map((x) => x.name)" label="Storage" /></span>
            </div>
            <p v-if="v.shown('storage')" class="err" role="alert">{{ v.shown('storage') }}</p>
          </div>
          <div v-if="!device.channels.some((c) => c.id === rule.channel)" class="row" title="A view area that is not a channel here, e.g. disabled on the camera. Saving keeps it.">
            <span class="grow">Camera</span>
            <span class="val">{{ channelLabel(device, rule.channel) }}</span>
          </div>
          <div v-else-if="device.channels.length > 1" class="row">
            <span class="grow">Camera</span>
            <span class="pocket fill"><SelectBox v-model="rule.channel" :options="device.channels.map((c) => ({ value: c.id, label: c.name }))" label="Camera" /></span>
          </div>
          <div class="row">
            <span class="grow">Stream profile</span>
            <span class="pocket fill">
              <SelectBox v-model="rule.streamProfile" :options="[{ value: '', label: 'Camera default' }, ...device.streamProfiles.map((p) => p.name)]" label="Stream profile" />
              <button class="round" aria-label="Create stream profile" @click="newProfile"><Icon name="plus" /></button>
            </span>
          </div>
          <Field v-model="rule.prebuffer" label="Prebuffer, seconds" icon="time" type="number" :error="v.shown('prebuffer')" @blur="v.touch('prebuffer')" />
          <Field v-if="rule.action === 'record'" v-model="rule.postbuffer" label="Postbuffer, seconds" icon="time" type="number" :error="v.shown('postbuffer')" @blur="v.touch('postbuffer')" />
        </div>
      </main>
    </div>
    <div v-if="rule.id" class="notch tl">
      <button class="pill icon danger" :class="{ armed }" :aria-label="armed ? 'Press again to delete the rule' : 'Delete rule'" :disabled="busy" @click="remove"><Icon :name="armed ? 'check' : 'trash'" /></button>
    </div>
    <div class="notch bc"><button class="pill primary" :disabled="busy || !v.valid.value" @click="save">{{ busy ? 'Saving…' : 'Save' }}</button></div>
  </div>
</template>
