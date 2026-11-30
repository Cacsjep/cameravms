<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { api } from '../api'
import { go } from '../router'
import { clockProblem, diskProblem, refresh, ruleLine, shownDisks, store, usable, fail } from '../store'
import { address, joinAddress, maxLength, required, splitAddress, useValidation, wholeNumber } from '../validate'
import Field from '../components/Field.vue'
import Icon from '../components/Icon.vue'

// One camera: how the backend reaches it, and its recording rules.
const props = defineProps<{ deviceId: string }>()

const device = computed(() => store.devices.find((d) => d.id === props.deviceId))
const form = reactive({ name: device.value?.name ?? '', host: '', port: 443, user: device.value?.user ?? '', password: '' })
// The address is edited as host and HTTPS port; stored together ("host:port", or the host alone on 443).
// Video comes over the same port (RTSP over WebSocket), so there is no RTSP port to set.
Object.assign(form, splitAddress(device.value?.address ?? ''))
const fullAddress = computed(() => joinAddress(form.host, form.port))
/** A port typed into the address field moves to the port field. */
function hostBlur() {
  const s = splitAddress(form.host)
  if (s.port !== 443 || s.host !== form.host.trim()) Object.assign(form, s)
  v.touch('address')
}
// Channel names, for a camera with several: empty uses "<device> · <camera's name for it>".
const labels = reactive<Record<string, string>>(Object.fromEntries((device.value?.channels ?? []).map((c) => [c.id, c.label ?? ''])))
const generated = (c: { id: string; cameraName?: string }) => `${form.name.trim() || device.value?.name} · ${c.cameraName || 'View ' + c.id.split('/')[1]}`
const busy = ref(false)
const armed = ref(false)
const local = computed(() => !!device.value?.local)

// Retention per storage: a number of days, or keep until the storage is full.
const disks = reactive((device.value?.disks ?? []).map((d) => ({ id: d.id, limit: d.retentionDays > 0, days: d.retentionDays || 30 })))
const diskAdvice: Record<string, string> = {
  missing: 'Until there is one, this camera cannot record',
  unmounted: "Mount it in the camera's own interface",
  unformatted: "Format it in the camera's own interface before recording",
  locked: "Unlock it in the camera's own interface, or replace the card",
  failed: 'Replace it. Recordings on it may be lost',
}
const diskError = (i: number) => (disks[i].limit && usable(device.value!.disks[i]) ? wholeNumber(disks[i].days, 1, 7000, 'Days') : '')

const v = useValidation({
  name: () => required(form.name, 'Name') || maxLength(form.name, 64, 'Name'),
  address: () => {
    if (local.value) return ''
    const e = address(form.host)
    if (e) return e
    const other = store.devices.find((d) => d.id !== props.deviceId && d.address === fullAddress.value)
    return other ? `This address is already used by ${other.name}` : ''
  },
  port: () => (local.value ? '' : wholeNumber(form.port, 1, 65535, 'Port')),
  disks: () => disks.map((_, i) => diskError(i)).find(Boolean) ?? '',
  user: () => (local.value ? '' : required(form.user, 'User') || (/\s/.test(form.user) ? 'A user name cannot contain spaces' : '')),
})

async function save() {
  if (!v.valid.value) return v.touchAll()
  busy.value = true
  try {
    await api.updateDevice(props.deviceId, { name: form.name.trim(), address: fullAddress.value, user: form.user.trim(), password: form.password, labels: { ...labels } })
    for (const d of disks) {
      const days = d.limit ? d.days : 0
      if (device.value?.disks.find((x) => x.id === d.id)?.retentionDays !== days) await api.setRetention(props.deviceId, d.id, days)
    }
    await refresh()
    go('config', 'devices')
  } catch (e) {
    fail(e)
    busy.value = false
  }
}

// Remove asks once more: the first press arms the button, the second removes.
async function remove() {
  if (!armed.value) {
    armed.value = true
    setTimeout(() => (armed.value = false), 3000)
    return
  }
  busy.value = true
  try {
    await api.removeDevice(props.deviceId)
    await refresh()
    go('config', 'devices')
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
        <div class="group tabular">
          <Field v-model="form.name" label="Name" icon="name" :error="v.shown('name')" @blur="v.touch('name')" />
          <template v-if="!device.local">
            <Field v-model="form.host" label="Address" icon="address" :error="v.shown('address')" @blur="hostBlur" />
            <Field v-model="form.port" label="HTTPS port" icon="port" type="number" :error="v.shown('port')" @blur="v.touch('port')" />
            <Field v-model="form.user" label="User" icon="user" :error="v.shown('user')" @blur="v.touch('user')" />
            <Field v-model="form.password" label="Password" icon="password" type="password" autocomplete="new-password" />
          </template>
          <div v-else class="row"><span class="grow">Address</span><span class="val">{{ device.address }}</span></div>
          <a class="row" :href="device.local ? '/' : 'https://' + fullAddress" target="_blank" rel="noopener noreferrer">
            <span class="grow">Open camera interface</span>
            <span class="cut end"><span class="go"><Icon name="open" /></span></span>
          </a>
        </div>
        <template v-if="device.channels.length > 1">
          <h2 class="cap">Channels</h2>
          <div class="group">
            <label v-for="c in device.channels" :key="c.id" class="row" :title="`Camera ${c.id.split('/')[1]}${c.source !== undefined ? ', sensor ' + (c.source + 1) : ''}`">
              <span class="grow">{{ c.cameraName || 'View ' + c.id.split('/')[1] }}</span>
              <span class="pocket fill"><input v-model="labels[c.id]" :placeholder="generated(c)" maxlength="64" autocomplete="off" spellcheck="false" :aria-label="`Name of ${c.cameraName || 'view ' + c.id.split('/')[1]}`" /></span>
            </label>
          </div>
        </template>
        <p v-if="!device.reachable" class="fault"><Icon name="warn" />{{ device.error || 'The camera cannot be reached' }}</p>
        <p v-else-if="clockProblem(device.id)" class="fault"><Icon name="clock" />{{ clockProblem(device.id) }}</p>
        <template v-for="(d, i) in device.reachable ? device.disks : []" :key="d.id">
          <template v-if="shownDisks(device).includes(d)">
          <h2 class="cap">{{ d.name }}</h2>
          <p v-if="!usable(d)" class="fault"><Icon name="warn" />{{ diskProblem(d) }}. {{ diskAdvice[d.status] }}</p>
          <div v-else class="group">
            <div class="row">
              <span class="grow">Keep recordings</span>
              <span class="pocket">
                <span class="seg mini" role="group" aria-label="Keep recordings">
                  <button :class="{ on: disks[i].limit }" @click="disks[i].limit = true">For days</button>
                  <button :class="{ on: !disks[i].limit }" @click="disks[i].limit = false">Until full</button>
                </span>
              </span>
            </div>
            <Field v-if="disks[i].limit" v-model="disks[i].days" label="Days" icon="time" type="number" :error="diskError(i)" />
          </div>
          </template>
        </template>
        <p v-if="device.reachable && !device.disks.length" class="fault"><Icon name="warn" />This camera has no storage. Add an SD card or a network share in the camera's own interface</p>
        <template v-if="device.reachable">
          <div class="caprow">
            <h2 class="cap">Recording rules</h2>
            <button class="round" aria-label="Add recording rule" @click="go('config', 'device', device.id, 'rule', 'new')"><Icon name="plus" /></button>
          </div>
          <div class="group">
            <button v-for="r in device.rules" :key="r.id" class="row one" :class="{ dim: !r.enabled }" @click="go('config', 'device', device.id, 'rule', r.id)">
              <span class="grow" data-cut><b>{{ r.name }}</b><span>{{ r.enabled ? '' : 'Off · ' }}{{ ruleLine(device, r) }}</span></span>
              <span class="cut end"><span class="go"><Icon name="chevron" /></span></span>
            </button>
            <div v-if="!device.rules.length" class="row dim">No recording rule defined yet</div>
          </div>
        </template>
      </main>
    </div>
    <div v-if="device && !device.local" class="notch tl">
      <button class="pill icon danger" :class="{ armed }" :aria-label="armed ? 'Press again to remove the device' : 'Remove device'" :disabled="busy" @click="remove"><Icon :name="armed ? 'check' : 'trash'" /></button>
    </div>
    <div class="notch bc"><button class="pill primary" :disabled="busy || !v.valid.value" @click="save">{{ busy ? 'Saving…' : 'Save' }}</button></div>
  </div>
</template>
