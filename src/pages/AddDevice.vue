<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api, type Found, type VerifyResult } from '../api'
import { fail, refresh, store } from '../store'
import { address, required } from '../validate'
import Field from '../components/Field.vue'
import Icon from '../components/Icon.vue'

// Add one camera or many at once, in a dialog over the device list. Two tabs say where the cameras come
// from: Discover picks them from the network search, Manual takes typed addresses (one per row, or a
// pasted list). Both feed one set of targets that share one account: Verify checks every target, six at
// a time, and writes the result on its row; Add then saves the ones that answered. Failures stay, so the
// account can be corrected for them; changing the user or password discards every earlier check.
const emit = defineEmits<{ close: [] }>()

const tab = ref<'discover' | 'manual'>('discover')
const found = ref<Found[] | null>(null)
const searchError = ref('')
const query = ref('')
const picked = reactive(new Set<string>())
const typed = ref<{ key: number; value: string }[]>([{ key: 0, value: '' }])
let nextKey = 1
const account = reactive({ user: '', password: '' })
const results = reactive(new Map<string, { info?: VerifyResult; error?: string }>())
const busy = ref<'' | 'verify' | 'save'>('')
const touched = ref(false)

// The trust boundary is said once, when the first camera besides the host is added.
const first = computed(() => !store.devices.some((d) => !d.local))

// ---- Discover ----

let searchRun = 0
async function search() {
  const mine = ++searchRun
  found.value = null
  searchError.value = ''
  let list: Found[] = []
  try {
    list = await api.discover()
  } catch (e) {
    searchError.value = (e instanceof Error && e.message) || 'The search did not finish'
  }
  if (mine !== searchRun) return
  found.value = list
  // A picked camera that did not answer this time is no longer picked, so nothing hidden is added.
  for (const a of [...picked]) if (!list.some((f) => f.address === a && !f.added)) toggle(a)
}

// Registered cameras answer the search too (the host camera always does); they are counted, not listed.
const fresh = computed(() => (found.value ?? []).filter((f) => !f.added))
const addedCount = computed(() => (found.value ?? []).length - fresh.value.length)
const words = computed(() => query.value.toLowerCase().split(/\s+/).filter(Boolean))
const shown = computed(() => {
  const list = fresh.value
  if (!words.value.length) return list
  return list.filter((f) => {
    const text = `${f.model} ${f.address} ${f.serial} ${f.name ?? ''} ${f.hostname ?? ''} ${f.mac ?? ''}`.toLowerCase()
    return words.value.every((w) => text.includes(w))
  })
})
const allShownPicked = computed(() => shown.value.length > 0 && shown.value.every((f) => picked.has(f.address)))

function toggle(a: string) {
  if (picked.delete(a)) {
    if (!manualTargets.value.includes(a)) results.delete(a)
  } else picked.add(a)
}
function toggleAll() {
  const on = !allShownPicked.value
  for (const f of shown.value) if (picked.has(f.address) !== on) toggle(f.address)
}

const short = (model: string) => model.replace(/^AXIS /, '') || 'Axis device'
/** The quiet details after the model: the name it was given, when it has one, then the serial. */
const details = (f: Found) => [f.name, f.serial].filter(Boolean).join(' · ')
function foundTip(f: Found) {
  const via = f.via?.map((v) => (v === 'mdns' ? 'Bonjour' : 'WS-Discovery')).join(' and ')
  const lines = [f.firmware && `AXIS OS ${f.firmware}`, f.hostname && `Hostname ${f.hostname}`, f.mac && `MAC ${f.mac}`, via && `Found by ${via}`]
  return lines.filter(Boolean).join(' · ') || undefined
}

// ---- Manual ----

/** Splits a pasted list (lines, commas, semicolons or spaces) into one row per address. */
function onPaste(i: number, e: ClipboardEvent) {
  const text = e.clipboardData?.getData('text') ?? ''
  const parts = text.split(/[\s,;]+/).filter(Boolean)
  if (parts.length < 2) return
  e.preventDefault()
  const rows = parts.map((value) => ({ key: nextKey++, value }))
  const keepCurrent = typed.value[i].value.trim() !== ''
  typed.value.splice(keepCurrent ? i + 1 : i, keepCurrent ? 0 : 1, ...rows)
  addressesChanged()
}
function addRow() {
  typed.value.push({ key: nextKey++, value: '' })
  nextTick(() => {
    const inputs = sheet.value?.querySelectorAll<HTMLInputElement>('.typed input')
    inputs?.[inputs.length - 1]?.focus()
  })
}
function removeRow(i: number) {
  typed.value.splice(i, 1)
  if (!typed.value.length) typed.value.push({ key: nextKey++, value: '' })
  addressesChanged()
}

/** The error for one typed row, or '' when it is fine or empty. */
function rowError(i: number) {
  const a = typed.value[i].value.trim()
  if (!a) return ''
  const e = address(a)
  if (e) return e
  const other = store.devices.find((d) => d.address === a)
  if (other) return `This camera is already added as ${other.name}`
  if (typed.value.findIndex((r) => r.value.trim() === a) < i) return 'This address is listed twice'
  return ''
}
const rowErrors = computed(() => typed.value.map((_, i) => rowError(i)))
const manualTargets = computed(() => typed.value.map((r, i) => (rowErrors.value[i] ? '' : r.value.trim())).filter(Boolean))

// A result belongs to an address; one that is no longer a target is dropped.
function addressesChanged() {
  const keep = new Set(targets.value)
  for (const a of [...results.keys()]) if (!keep.has(a)) results.delete(a)
}

// ---- Shared account, verify and add ----

const targets = computed(() => [...new Set([...picked, ...manualTargets.value])])
const pending = computed(() => targets.value.filter((a) => !results.has(a)))
const ready = computed(() => targets.value.filter((a) => results.get(a)?.info))
const failed = computed(() => targets.value.filter((a) => results.get(a)?.error))

const userError = computed(() => required(account.user, 'User') || (/\s/.test(account.user) ? 'A user name cannot contain spaces' : ''))
const passwordError = computed(() => required(account.password, 'Password'))
const accountValid = computed(() => !userError.value && !passwordError.value)
const manualValid = computed(() => rowErrors.value.every((e) => !e))

// The account is shared by every target, so changing it makes all earlier checks worthless.
function accountChanged() {
  results.clear()
}

const label = computed(() => {
  if (busy.value === 'verify') return 'Verifying…'
  if (busy.value === 'save') return 'Adding…'
  if (pending.value.length) return pending.value.length > 1 ? `Verify ${pending.value.length}` : 'Verify'
  if (ready.value.length) return ready.value.length > 1 ? `Add ${ready.value.length}` : 'Add'
  return 'Verify'
})

const summary = computed(() => {
  const n = targets.value.length
  if (!n) return tab.value === 'discover' ? 'Pick cameras from the list, or type addresses under Manual' : 'Type one address per row, or paste a list'
  const fromList = picked.size
  const fromTyped = targets.value.length - fromList
  const where = fromList && fromTyped ? ` (${fromList} found, ${fromTyped} typed)` : ''
  const bits = [`${n} ${n === 1 ? 'camera' : 'cameras'}${where}`]
  if (ready.value.length) bits.push(`${ready.value.length} ready`)
  if (failed.value.length) bits.push(`${failed.value.length} failed`)
  return bits.join(' · ')
})

/** Runs a task for every address, six at a time. Each camera is a different host, so this never floods one. */
async function each(list: string[], task: (a: string) => Promise<void>) {
  const queue = [...list]
  await Promise.all(Array.from({ length: 6 }, async () => {
    for (let a = queue.shift(); a; a = queue.shift()) await task(a)
  }))
}

async function verify() {
  busy.value = 'verify'
  const user = account.user.trim()
  const password = account.password
  await each(pending.value, async (a) => {
    let r: { info?: VerifyResult; error?: string }
    try {
      r = { info: await api.verify(a, user, password) }
    } catch (e) {
      r = { error: (e instanceof Error && e.message) || 'The camera did not answer' }
    }
    // The account changed while this camera was checked: its answer is for the old one.
    if (user === account.user.trim() && password === account.password && targets.value.includes(a)) results.set(a, r)
  })
  busy.value = ''
}

async function add() {
  busy.value = 'save'
  const user = account.user.trim()
  const list = ready.value
  // A camera that cannot be added after all (it stopped answering, or was added meanwhile) keeps its row and says why.
  const added: string[] = []
  await each(list, async (a) => {
    try {
      await api.addDevice(a, user, account.password, results.get(a)!.info!)
      added.push(a)
    } catch (e) {
      results.set(a, { error: (e instanceof Error && e.message) || 'The camera could not be added' })
    }
  })
  await refresh().catch(fail)
  for (const a of added) {
    picked.delete(a)
    results.delete(a)
  }
  typed.value = typed.value.filter((r) => !added.includes(r.value.trim()))
  if (!typed.value.length) typed.value.push({ key: nextKey++, value: '' })
  found.value = (found.value ?? []).filter((f) => !added.includes(f.address))
  busy.value = ''
  // Cameras that failed stay in the dialog, so the account can be corrected for them.
  if (!targets.value.length) emit('close')
}

function submit() {
  touched.value = true
  if (busy.value || !accountValid.value || !manualValid.value) return
  if (pending.value.length) verify()
  else if (ready.value.length) add()
}

function clockTip(s: number) {
  return `Its clock is ${Math.abs(s)} s ${s < 0 ? 'behind' : 'ahead of'} this camera. Recordings may appear shifted; set up NTP on it`
}

// ---- Dialog: Esc and the close button close it, focus stays inside while it is open ----

const sheet = ref<HTMLElement>()
let opener: HTMLElement | null = null

function close() {
  emit('close')
}

function focusables() {
  return [...(sheet.value?.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), [tabindex]:not([tabindex="-1"])') ?? [])].filter((el) => el.offsetParent !== null)
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.stopPropagation() // close the dialog, not anything behind it
    close()
  } else if (e.key === 'Tab') {
    const list = focusables()
    if (!list.length) return
    const at = list.indexOf(document.activeElement as HTMLElement)
    if (e.shiftKey && at <= 0) {
      e.preventDefault()
      list[list.length - 1].focus()
    } else if (!e.shiftKey && at === list.length - 1) {
      e.preventDefault()
      list[0].focus()
    }
  }
}

// Keep focus inside the dialog, also when it comes back from the browser's own controls.
function trap(e: FocusEvent) {
  if (e.target instanceof Node && sheet.value && !sheet.value.contains(e.target)) focusables()[0]?.focus()
}

function switchTab(t: 'discover' | 'manual') {
  tab.value = t
  nextTick(() => sheet.value?.querySelector<HTMLInputElement>(t === 'discover' ? '.found-search input' : '.typed input')?.focus())
}

onMounted(() => {
  opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
  document.addEventListener('focusin', trap)
  nextTick(() => sheet.value?.querySelector<HTMLInputElement>('.found-search input')?.focus())
  search()
})
onBeforeUnmount(() => {
  document.removeEventListener('focusin', trap)
  searchRun++
  // The plus button that opened the dialog is drawn again by the device list; give focus back to it.
  nextTick(() => (opener?.isConnected ? opener : document.querySelector<HTMLElement>('[aria-label="Add device"]'))?.focus())
})
</script>

<template>
  <Teleport to="body">
    <div class="add-back" @pointerdown.self="close">
      <div ref="sheet" class="add-sheet" role="dialog" aria-modal="true" aria-labelledby="add-title" @keydown="onKey">
        <div class="add-head">
          <button class="round" aria-label="Close" @click="close"><Icon name="close" /></button>
          <h2 id="add-title" class="add-title">Add cameras</h2>
          <div class="seg mini add-tabs" role="tablist" aria-label="Where the cameras come from">
            <button
              id="add-tab-discover" role="tab" :class="{ on: tab === 'discover' }" :aria-selected="tab === 'discover'" aria-controls="add-discover"
              :tabindex="tab === 'discover' ? 0 : -1" @click="switchTab('discover')" @keydown.right.prevent="switchTab('manual')"
            >Discover<span v-if="picked.size" class="add-badge tabular">{{ picked.size }}</span></button>
            <button
              id="add-tab-manual" role="tab" :class="{ on: tab === 'manual' }" :aria-selected="tab === 'manual'" aria-controls="add-manual"
              :tabindex="tab === 'manual' ? 0 : -1" @click="switchTab('manual')" @keydown.left.prevent="switchTab('discover')"
            >Manual<span v-if="manualTargets.length" class="add-badge tabular">{{ manualTargets.length }}</span></button>
          </div>
        </div>

        <div class="add-body">
          <!-- Discover: the network search, filtered by any word of model, address, serial, name or MAC. -->
          <section v-show="tab === 'discover'" id="add-discover" role="tabpanel" aria-labelledby="add-tab-discover" class="add-section">
            <div class="caprow">
              <h3 class="cap">
                Found on network<template v-if="found"> · {{ shown.length === fresh.length ? fresh.length : `${shown.length} of ${fresh.length}` }}</template><template v-if="addedCount"> · {{ addedCount }} already added</template>
              </h3>
              <span class="add-tools">
                <button class="round" aria-label="Search again" :disabled="!found || !!busy" @click="search"><Icon :name="found ? 'refresh' : 'spinner'" :class="{ 'add-spin': !found }" /></button>
                <button class="pill small" :disabled="!shown.length || !!busy" @click="toggleAll">{{ allShownPicked ? 'Deselect All' : 'Select All' }}</button>
              </span>
            </div>
            <div class="group">
              <label class="row found-search">Search
                <span class="pocket fill"><input v-model="query" type="search" data-icon="search" placeholder="Model, address, serial" autocomplete="off" spellcheck="false" /><span class="ficon"><Icon name="search" /></span></span>
              </label>
              <div class="found" role="group" aria-label="Cameras found on the network">
                <div v-if="!found" class="row dim">Searching the network…</div>
                <div v-else-if="searchError" class="row add-note"><Icon name="warn" />{{ searchError }}</div>
                <div v-else-if="!fresh.length" class="row dim add-empty">{{ addedCount ? 'Every camera that answered is added already.' : 'No Axis camera answered.' }} The search only reaches this camera's own network; add others under Manual</div>
                <div v-else-if="!shown.length" class="row dim">No camera matches “{{ query }}”</div>
                <button
                  v-for="f in shown" :key="f.address" class="row one" :aria-pressed="picked.has(f.address)" :disabled="!!busy"
                  :data-tip="foundTip(f)" @click="toggle(f.address)"
                >
                  <span class="grow"><b>{{ short(f.model) }}</b><span class="tabular">{{ f.address }}</span><span class="add-serial tabular">{{ details(f) }}</span></span>
                  <span v-if="results.get(f.address)?.error" class="stat bad" data-cut><Icon name="warn" />{{ results.get(f.address)!.error }}</span>
                  <span v-else-if="results.get(f.address)?.info" class="stat tabular">
                    <span v-if="Math.abs(results.get(f.address)!.info!.clockOffsetSeconds) > 2" class="clock" :data-tip="clockTip(results.get(f.address)!.info!.clockOffsetSeconds)"><Icon name="clock" /></span>
                    AXIS OS {{ results.get(f.address)!.info!.firmware }}
                  </span>
                  <span class="cut end"><span class="go" :class="{ picked: picked.has(f.address) }"><Icon :name="picked.has(f.address) ? 'check' : 'plus'" /></span></span>
                </button>
              </div>
            </div>
          </section>

          <!-- Manual: one address per row; a pasted list becomes several rows. -->
          <section v-show="tab === 'manual'" id="add-manual" role="tabpanel" aria-labelledby="add-tab-manual" class="add-section">
            <div class="caprow">
              <h3 class="cap">Addresses</h3>
              <button class="round" aria-label="Add another address" :disabled="!!busy" @click="addRow"><Icon name="plus" /></button>
            </div>
            <div class="group typed tabular">
              <div v-for="(r, i) in typed" :key="r.key" class="field" :class="{ bad: !!rowErrors[i] || !!results.get(r.value.trim())?.error }">
                <label class="row">
                  <span class="grow typed-label">
                    <template v-if="results.get(r.value.trim())?.info">
                      <b>{{ short(results.get(r.value.trim())!.info!.model) }}</b>
                      <span class="add-serial">AXIS OS {{ results.get(r.value.trim())!.info!.firmware }}</span>
                    </template>
                    <template v-else>Address</template>
                  </span>
                  <span class="pocket fill">
                    <input
                      v-model="r.value" placeholder="192.168.1.20 or camera.local:8443" autocomplete="off" spellcheck="false" :disabled="!!busy"
                      :aria-invalid="!!rowErrors[i]" :aria-label="`Address ${i + 1}`"
                      @input="addressesChanged" @paste="onPaste(i, $event)" @keydown.enter.prevent="i === typed.length - 1 && r.value.trim() ? addRow() : undefined"
                    />
                    <button v-if="typed.length > 1 || r.value" type="button" class="round" :aria-label="`Remove address ${i + 1}`" :disabled="!!busy" @click="removeRow(i)"><Icon name="close" :size="18" /></button>
                  </span>
                </label>
                <p v-if="rowErrors[i] || results.get(r.value.trim())?.error" class="err" role="alert">{{ rowErrors[i] || results.get(r.value.trim())!.error }}</p>
              </div>
            </div>
            <p class="add-hint">IP address or hostname, with :port only when the camera does not use 443. The connection is always HTTPS. Paste a list to add many at once.</p>
          </section>
        </div>

        <!-- Shared by both tabs: one account for every camera, then Verify and Add. -->
        <div class="add-foot">
          <div class="group tabular add-account" @keydown.enter="submit">
            <Field v-model="account.user" label="User" icon="user" autocomplete="off" :error="touched || account.user ? userError : ''" @update:model-value="accountChanged" />
            <Field v-model="account.password" label="Password" icon="password" type="password" autocomplete="new-password" :error="touched || account.password ? passwordError : ''" @update:model-value="accountChanged" />
          </div>
          <p v-if="first" class="add-note"><Icon name="info" />Anyone with admin rights on this camera can watch and configure every camera added here. Use an admin account made only for this app on each camera.</p>
          <div class="add-actions">
            <span class="add-summary" aria-live="polite">{{ summary }}</span>
            <button class="pill primary" :disabled="!!busy || !manualValid || (!pending.length && !ready.length)" @click="submit">{{ label }}</button>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
/* A centred sheet over a dimmed backdrop. Its surface is the configuration panel's, so fields and
   strips keep their cut-out look; at phone width it fills the screen. */
.add-back { position: fixed; inset: 0; z-index: 80; display: flex; align-items: center; justify-content: center; padding: 16px; background: rgba(0, 0, 0, 0.55); }
.add-sheet {
  width: min(720px, 100%); height: min(820px, calc(100vh - 32px)); height: min(820px, calc(100dvh - 32px)); box-sizing: border-box;
  display: flex; flex-direction: column; border-radius: 20px; overflow: hidden;
  background: var(--panel); color: var(--text); box-shadow: 0 14px 44px rgba(0, 0, 0, 0.55), 0 0 0 1px var(--sep);
}
.add-head { flex: none; display: flex; align-items: center; gap: 10px; padding: 12px 12px 8px; }
.add-title { flex: 1; min-width: 0; margin: 0; font-size: 15px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.add-tabs button { display: inline-flex; align-items: center; gap: 6px; min-width: 96px; justify-content: center; }
.add-badge { min-width: 18px; height: 18px; padding: 0 5px; box-sizing: border-box; border-radius: 9px; background: var(--fill); color: var(--on-fill); font-size: 11px; line-height: 18px; }
.add-body { flex: 1; min-height: 0; overflow-y: auto; padding: 8px 16px 12px; scrollbar-width: thin; scrollbar-color: var(--sep) transparent; }
.add-section { display: flex; flex-direction: column; gap: 20px; }
.add-section .caprow { margin-bottom: -12px; }
.add-tools { display: flex; align-items: center; gap: 6px; }
.add-spin { animation: spin 0.9s linear infinite; }

/* A long search result scrolls inside its own box. */
.found { display: flex; flex-direction: column; gap: 4px; max-height: min(52vh, 480px); overflow-y: auto; border-radius: var(--r); scrollbar-width: thin; scrollbar-color: var(--sep) transparent; }
.found .row { flex: none; }
.found button.row:disabled { opacity: 1; }
.found .grow { flex: 0 1 auto; max-width: 100%; }
.found .grow span + span { margin-left: 10px; }
.add-serial { color: var(--sec); font-size: 13px; }
.add-empty { min-height: 64px; line-height: 1.4; }
.stat { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-end; gap: 6px; font-size: 13px; color: var(--sec); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.stat.bad { display: block; text-align: right; color: var(--text); }
.stat svg { flex: none; color: var(--orange); vertical-align: -3px; }
.stat.bad svg { margin-right: 6px; }
.clock { display: flex; }

/* Typed addresses: each row is a field; once checked, its label shows what answered. */
.typed .row { gap: 12px; }
.typed-label { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.typed-label b { color: var(--text); font-weight: 600; margin-right: 8px; }
.typed .pocket.fill { flex-basis: 64%; }
.typed .pocket .round { width: 38px; height: 38px; flex: none; color: var(--sec); }
.add-hint { margin: -12px 2px 0; font-size: 12px; line-height: 1.4; color: var(--sec); }

.add-foot { flex: none; display: flex; flex-direction: column; gap: 8px; padding: 12px 16px 16px; border-top: 1px solid var(--sep); }
.add-note { display: flex; align-items: flex-start; gap: 10px; margin: 0; padding: 10px 16px; border-radius: var(--r); background: var(--label); color: var(--sec); font-size: 12px; line-height: 1.4; }
.add-note svg { flex: none; margin-top: -1px; color: var(--sec); }
.found .add-note { min-height: 48px; align-items: center; color: var(--text); font-size: 13px; }
.found .add-note svg { color: var(--orange); }
.add-actions { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding-top: 4px; }
.add-summary { min-width: 0; font-size: 13px; color: var(--sec); }
.add-actions .pill.primary { flex: none; min-width: 120px; }

@media (max-width: 599px) {
  .add-back { padding: 0; }
  .add-sheet { width: 100%; height: 100%; border-radius: 0; box-shadow: none; }
  .add-head { flex-wrap: wrap; }
  .add-title { order: 0; }
  .add-tabs { order: 1; flex-basis: 100%; }
  .add-tabs button { flex: 1; min-width: 0; }
  .found .add-serial { display: none; }
  .add-summary { font-size: 12px; }
}
</style>
