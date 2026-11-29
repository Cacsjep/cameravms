<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { api, type Found, type VerifyResult } from '../api'
import { go } from '../router'
import { fail, refresh, store } from '../store'
import { address, required, useValidation } from '../validate'
import Field from '../components/Field.vue'
import Icon from '../components/Icon.vue'

// Add one camera or many at once: pick them from the search result (or type one address),
// give the account they share, verify them all, then add the ones that answered.
const found = ref<Found[] | null>(null)
const query = ref('')
const picked = reactive(new Set<string>())
const form = reactive({ address: '', user: '', password: '' })
const results = reactive(new Map<string, { info?: VerifyResult; error?: string }>())
const busy = ref<'' | 'verify' | 'save'>('')

const v = useValidation({
  address: () => {
    const a = form.address.trim()
    if (!a) return ''
    const e = address(a)
    if (e) return e
    const other = store.devices.find((d) => d.address === a)
    return other ? `This camera is already added as ${other.name}` : ''
  },
  user: () => required(form.user, 'User') || (/\s/.test(form.user) ? 'A user name cannot contain spaces' : ''),
  password: () => required(form.password, 'Password'),
})

const manual = computed(() => (v.errors.value.address ? '' : form.address.trim()))
const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  const list = found.value ?? []
  return q ? list.filter((f) => `${f.model} ${f.address} ${f.serial}`.toLowerCase().includes(q)) : list
})
const allShownPicked = computed(() => shown.value.length > 0 && shown.value.every((f) => picked.has(f.address)))
const targets = computed(() => [...picked, ...(manual.value && !picked.has(manual.value) ? [manual.value] : [])])
const pending = computed(() => targets.value.filter((a) => !results.has(a)))
const ready = computed(() => targets.value.filter((a) => results.get(a)?.info))

const label = computed(() => {
  if (busy.value === 'verify') return 'Verifying…'
  if (busy.value === 'save') return 'Adding…'
  if (pending.value.length) return pending.value.length > 1 ? `Verify ${pending.value.length}` : 'Verify'
  if (ready.value.length) return ready.value.length > 1 ? `Add ${ready.value.length}` : 'Add'
  return 'Verify'
})

async function search() {
  found.value = null
  const list = await api.discover().catch((e) => (fail(e), []))
  found.value = list
  for (const a of [...picked]) if (!list.some((f) => f.address === a)) toggle(a)
}
onMounted(search)

function toggle(a: string) {
  if (picked.delete(a)) results.delete(a)
  else picked.add(a)
}

function toggleAll() {
  const on = !allShownPicked.value
  for (const f of shown.value) if (picked.has(f.address) !== on) toggle(f.address)
}

// The account is shared by every picked camera, so changing it makes all earlier checks worthless.
function accountChanged() {
  results.clear()
}
function addressChanged() {
  for (const a of [...results.keys()]) if (!picked.has(a)) results.delete(a)
}

/** Runs a task for every address, six at a time. */
async function each(list: string[], task: (a: string) => Promise<void>) {
  const queue = [...list]
  await Promise.all(Array.from({ length: 6 }, async () => {
    for (let a = queue.shift(); a; a = queue.shift()) await task(a)
  }))
}

async function verify() {
  busy.value = 'verify'
  const user = form.user.trim()
  await each(pending.value, async (a) => {
    try {
      results.set(a, { info: await api.verify(a, user, form.password) })
    } catch (e) {
      results.set(a, { error: (e instanceof Error && e.message) || 'The camera did not answer' })
    }
  })
  busy.value = ''
}

async function add() {
  busy.value = 'save'
  const user = form.user.trim()
  const list = ready.value
  // A camera that cannot be added after all (it stopped answering, or was added meanwhile) keeps its row and says why.
  const added: string[] = []
  await each(list, async (a) => {
    try {
      await api.addDevice(a, user, form.password, results.get(a)!.info!)
      added.push(a)
    } catch (e) {
      results.set(a, { error: (e instanceof Error && e.message) || 'The camera could not be added' })
    }
  })
  await refresh()
  for (const a of added) {
    picked.delete(a)
    results.delete(a)
    if (a === manual.value) form.address = ''
  }
  found.value = (found.value ?? []).filter((f) => !added.includes(f.address))
  busy.value = ''
  // Cameras that failed the check stay in the panel, so the account can be corrected for them.
  if (!targets.value.length) go('config', 'devices')
}

function submit() {
  if (!v.valid.value || busy.value) return
  if (pending.value.length) verify()
  else if (ready.value.length) add()
}

function clockTip(s: number) {
  return `Its clock is ${Math.abs(s)} s ${s < 0 ? 'behind' : 'ahead of'} this camera. Recordings may appear shifted`
}
</script>

<template>
  <div class="pane">
    <div class="panel">
      <main>
        <div class="caprow">
          <h2 class="cap">Found on network<template v-if="found"> · {{ found.length }}</template></h2>
          <span class="tools">
            <button class="round" aria-label="Search again" :disabled="!found || !!busy" @click="search"><Icon name="refresh" /></button>
            <button class="pill small" :disabled="!shown.length || !!busy" @click="toggleAll">{{ allShownPicked ? 'Deselect All' : 'Select All' }}</button>
          </span>
        </div>
        <div class="group">
          <label class="row">Search
            <span class="pocket fill"><input v-model="query" data-icon="search" autocomplete="off" spellcheck="false" /><span class="ficon"><Icon name="search" /></span></span>
          </label>
          <div class="found">
            <div v-if="!found" class="row dim">Searching…</div>
            <div v-else-if="!found.length" class="row dim">No new cameras</div>
            <div v-else-if="!shown.length" class="row dim">No camera matches</div>
            <button v-for="f in shown" :key="f.serial" class="row one" :aria-pressed="picked.has(f.address)" :disabled="!!busy" @click="toggle(f.address)">
              <span class="grow"><b>{{ f.model.replace(/^AXIS /, '') }}</b><span class="tabular">{{ f.address }}</span></span>
              <span v-if="results.get(f.address)?.error" class="stat bad" data-cut><Icon name="warn" />{{ results.get(f.address)!.error }}</span>
              <span v-else-if="results.get(f.address)?.info" class="stat tabular">
                <span v-if="Math.abs(results.get(f.address)!.info!.clockOffsetSeconds) > 2" class="clock" :data-tip="clockTip(results.get(f.address)!.info!.clockOffsetSeconds)"><Icon name="warn" /></span>
                {{ results.get(f.address)!.info!.firmware }}
              </span>
              <span class="cut end"><span class="go" :class="{ picked: picked.has(f.address) }"><Icon :name="picked.has(f.address) ? 'check' : 'plus'" /></span></span>
            </button>
          </div>
        </div>
        <h2 class="cap">Connection</h2>
        <div class="group tabular">
          <Field v-model="form.address" label="Address" icon="address" :error="v.shown('address') || results.get(manual)?.error" @update:model-value="addressChanged" />
          <Field v-model="form.user" label="User" icon="user" :error="v.shown('user')" @update:model-value="accountChanged" />
          <Field v-model="form.password" label="Password" icon="password" type="password" autocomplete="new-password" :error="v.shown('password')" @update:model-value="accountChanged" />
          <div v-if="manual && results.get(manual)?.info" class="row one">
            <span class="grow"><b class="val">{{ results.get(manual)!.info!.model.replace(/^AXIS /, '') }}</b><span>{{ results.get(manual)!.info!.serial }}</span></span>
            <span class="val">{{ results.get(manual)!.info!.firmware }}</span>
          </div>
        </div>
      </main>
    </div>
    <div class="notch bc">
      <button class="pill primary" :disabled="!!busy || !v.valid.value || (!pending.length && !ready.length)" @click="submit">{{ label }}</button>
    </div>
  </div>
</template>

<style scoped>
.tools { display: flex; align-items: center; gap: 6px; }
/* A long search result scrolls inside its own box, so the account fields stay in reach. */
.found { display: flex; flex-direction: column; gap: 4px; max-height: min(46vh, 460px); overflow-y: auto; border-radius: var(--r); scrollbar-width: thin; scrollbar-color: var(--sep) transparent; }
.found .row { flex: none; }
.found button.row:disabled { opacity: 1; }
.found .grow { flex: 0 0 auto; max-width: 100%; }
.stat { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-end; gap: 6px; font-size: 13px; color: var(--sec); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.stat.bad { display: block; text-align: right; color: var(--text); }
.stat svg { flex: none; color: var(--orange); vertical-align: -3px; }
.stat.bad svg { margin-right: 6px; }
.clock { display: flex; }
</style>
