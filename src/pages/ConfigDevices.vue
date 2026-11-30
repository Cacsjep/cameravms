<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { go } from '../router'
import type { Device } from '../api'
import { bytes, clockProblem, diskProblem, freePercent, shownDisks, store } from '../store'
import Icon from '../components/Icon.vue'
import ConfigTabs from '../components/ConfigTabs.vue'
import AddDevice from './AddDevice.vue'
import DeviceEdit from './DeviceEdit.vue'
import RuleEdit from './RuleEdit.vue'
import StreamProfileEdit from './StreamProfileEdit.vue'

// All cameras in one plain table. Clicking one slides its details and recording rules in from the right.
const props = defineProps<{ side: { kind: 'add' | 'device' | 'rule' | 'profile'; deviceId: string; ruleId: string } | null }>()

const admin = store.role === 'admin'
const close = () => {
  store.ruleDraft = null // a rule kept while creating a stream profile is dropped with the panel
  go('config', 'devices')
}
// Adding cameras is a dialog over the list; editors slide in beside it. Both are admin-only.
const adding = computed(() => admin && props.side?.kind === 'add')
const panel = computed(() => (admin && props.side && props.side.kind !== 'add' ? props.side : null))

const count = (d: Device) => d.rules.filter((r) => r.enabled).length

function rulesTip(d: Device) {
  const n = count(d)
  return n ? `${n} active recording ${n === 1 ? 'rule' : 'rules'}` : 'No recording rule defined yet'
}

// Escape closes the panel, but not while typing in a field (that would drop the edits) and not when a
// control inside already used the key (a list closing).
function onKey(e: KeyboardEvent) {
  if (e.key !== 'Escape' || !panel.value || e.defaultPrevented) return
  const t = e.target
  if (t instanceof HTMLElement && (t.isContentEditable || t.closest('input, textarea, select'))) return
  close()
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

</script>

<template>
  <div class="screen">
    <div class="split" :class="{ open: !!panel }">
      <div class="panel tablepanel">
        <main class="xwide">
          <div class="table" :class="{ op: !admin }">
            <div class="trow th">
              <span>Name</span><span class="c-addr">Address</span><span class="c-model">Model</span><span class="c-os">AXIS OS</span>
              <span class="disk"><span>Storage</span><span class="c-bar">Used</span><span /><span>Keeps</span></span>
              <span>Rules</span>
            </div>
            <component
              :is="admin ? 'button' : 'div'" v-for="d in store.devices" :key="d.id" class="trow row-strip"
              :class="{ dim: !d.reachable, on: panel?.deviceId === d.id, plain: !admin }"
              @click="admin && go('config', 'device', d.id, 'edit')"
            >
              <span class="cut start"><span class="go"><Icon name="camera" /></span></span>
              <span class="name" data-cut>
                <span v-if="clockProblem(d.id)" class="clock-warn" :title="clockProblem(d.id)" :aria-label="clockProblem(d.id)" role="img"><Icon name="clock" /></span>{{ d.name }}
              </span>
              <span class="c-addr tabular" data-cut>{{ d.address }}</span>
              <span class="c-model" data-cut>{{ d.model }}</span>
              <span class="c-os tabular" data-cut>{{ d.firmware }}</span>
              <span class="disks">
                <template v-if="d.reachable">
                  <span v-for="x in shownDisks(d).filter((x) => diskProblem(x))" :key="x.id" class="fault" data-cut><Icon name="warn" />{{ diskProblem(x) }}</span>
                  <span v-for="x in shownDisks(d).filter((x) => !diskProblem(x))" :key="x.id" class="disk">
                    <span class="tabular" :data-tip="x.name">{{ bytes(x.totalBytes) }}</span>
                    <span class="bar c-bar" :class="{ low: freePercent(x) < 10 }" :data-tip="`${bytes(x.freeBytes)} of ${bytes(x.totalBytes)} free`"><i :style="{ width: 100 - freePercent(x) + '%' }" /></span>
                    <span class="tabular">{{ 100 - freePercent(x) }} %</span>
                    <span class="keep tabular" :data-tip="x.retentionDays ? `Keeps recordings for ${x.retentionDays} days` : 'Keeps recordings until the storage is full'">
                      <Icon :name="x.retentionDays ? 'clock' : 'infinity'" />{{ x.retentionDays ? x.retentionDays + ' d' : '' }}
                    </span>
                  </span>
                  <span v-if="!d.disks.length" class="fault"><Icon name="warn" />No storage</span>
                </template>
                <span v-else class="fault" data-cut><Icon name="warn" />{{ d.error || 'The camera cannot be reached' }}</span>
              </span>
              <span class="rules tabular" :class="{ none: !count(d) }" :data-tip="d.reachable ? rulesTip(d) : undefined">
                <template v-if="d.reachable"><Icon name="rec" />{{ count(d) }}</template>
              </span>
              <span v-if="admin" class="cut end"><span class="go"><Icon name="chevron" /></span></span>
            </component>
          </div>
        </main>
      </div>
      <Transition name="side">
        <aside v-if="panel" class="side">
          <DeviceEdit v-if="panel.kind === 'device'" :key="panel.deviceId" :device-id="panel.deviceId" />
          <RuleEdit v-else-if="panel.kind === 'rule'" :key="panel.deviceId + panel.ruleId" :device-id="panel.deviceId" :rule-id="panel.ruleId" />
          <StreamProfileEdit v-else :key="'p' + panel.deviceId" :device-id="panel.deviceId" :rule-id="panel.ruleId" />
        </aside>
      </Transition>
    </div>
    <div class="notch tl" :class="{ under: !!panel }"><button class="pill" @click="go()">Done</button></div>
    <div v-if="panel" class="notch tr">
      <button class="pill icon" aria-label="Close" @click="close"><Icon name="close" /></button>
    </div>
    <div v-else-if="admin" class="notch tr">
      <button class="pill icon" aria-label="Add device" @click="go('config', 'add')"><Icon name="plus" /></button>
    </div>
    <ConfigTabs active="devices" :class="{ under: !!panel }" />
    <AddDevice v-if="adding" @close="close" />
  </div>
</template>

<style scoped>
.split { flex: 1; min-height: 0; display: flex; padding: var(--gap); }
.split .panel { margin: 0; min-width: 0; }

/* The editor is a second panel that slides in from the right and pushes the list narrower. */
.side { flex: none; width: 440px; max-width: 100%; margin-left: 4px; display: flex; overflow: hidden; }
.side > * { flex: none; width: 440px; max-width: 100vw; }
.side-enter-active, .side-leave-active { transition: width 0.32s cubic-bezier(0.22, 1, 0.36, 1), margin-left 0.32s, opacity 0.2s; }
.side-enter-from, .side-leave-to { width: 0; margin-left: 0; opacity: 0; }
@media (max-width: 899px) {
  .split.open .tablepanel { display: none; }
  .side, .side > * { width: 100%; margin-left: 0; }
  .under { display: none; }
}

/* A table in our own style: every camera is one strip with aligned columns. The strip's right end
   curves inward around the round open button, the same inverted-corner idea as the screen's notches. */
.tablepanel { container-type: inline-size; }
.table { display: flex; flex-direction: column; gap: 4px; }
.trow {
  --addr: minmax(0, 1.1fr); --model: minmax(0, 1fr); --os: minmax(0, 0.7fr);
  position: relative; display: grid; align-items: center; column-gap: 16px; width: 100%; box-sizing: border-box; text-align: left;
  grid-template-columns: minmax(0, 1.5fr) var(--addr,) var(--model,) var(--os,) minmax(230px, 3.4fr) 44px;
  padding: 0 70px 0 62px;
}
.trow span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.trow.th { min-height: 28px; font-size: 12px; color: var(--sec); }
.row-strip { min-height: 48px; border-radius: var(--r); background: var(--strip); overflow: hidden; color: var(--sec); transition: background 0.15s; }
.row-strip { font-size: 13px; }
.row-strip .name { color: var(--text); font-weight: 600; font-size: 15px; }
/* Storage: one line per disk with its size, a bar for how full it is, and how long it keeps recordings. */
.disks { display: flex; flex-direction: column; gap: 3px; padding: 4px 0; }
.disk { display: grid; grid-template-columns: 72px minmax(40px, 170px) 42px 56px; align-items: center; column-gap: 10px; }
.keep, .rules { display: flex; align-items: center; gap: 6px; }
.bar { height: 6px; border-radius: 3px; background: var(--panel); overflow: visible; }
.bar i { display: block; height: 100%; min-width: 3px; border-radius: 3px; background: var(--rec); }
.bar.low i { background: var(--orange); }
.rules { color: var(--text); }
.rules.none { color: var(--sec); }
.fault { display: block; color: var(--text); }
.fault svg { margin: -3px 8px 0 0; vertical-align: middle; color: var(--orange); }
.row-strip.dim .name { color: var(--sec); }
.row-strip.plain, .op .trow { padding-right: 18px; }
button.row-strip:hover, .row-strip.on { background: var(--strip-hover); }
.cut .go { overflow: visible; }
button.row-strip:hover .cut.end .go, .row-strip.on .cut.end .go { background: var(--group-hover); }
/* Operators do not see addresses. */
.op .trow { --addr: initial; }
.op .c-addr { display: none; }
/* Less room (small window, or the side panel is open): drop the least important columns first. */
@container (max-width: 940px) { .trow { --os: initial; } .c-os { display: none; } }
@container (max-width: 780px) { .trow { --model: initial; } .c-model { display: none; } }
@container (max-width: 620px) {
  .trow { --addr: initial; grid-template-columns: minmax(90px, 1fr) minmax(190px, 1.6fr) 44px; }
  .c-addr, .c-bar { display: none; }
  .disk { grid-template-columns: 72px 42px 56px; }
}
</style>
