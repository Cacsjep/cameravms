<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { api, type Condition } from '../api'
import Icon from './Icon.vue'

// The rule's trigger: a button in the strip's pocket that opens a dialog to search the camera's events.
// A camera offers dozens of events, so a plain drop-down is too long to scan; the dialog filters by
// any word of the label, the group or the topic, and lists the events by group.
// Opening the dialog reads the events from the camera again: an app started since the device list was
// read brings its own events. Until the answer is there, the list read with the device is shown.
const props = defineProps<{ modelValue: string; deviceId: string; conditions: Condition[]; current: Condition | undefined }>()
const emit = defineEmits<{ 'update:modelValue': [id: string]; loaded: [list: Condition[]] }>()

const loading = ref(false)
const loadError = ref('')
let asked = 0
function reload() {
  const mine = ++asked
  loading.value = true
  loadError.value = ''
  api
    .conditions(props.deviceId)
    .then(
      (list) => mine === asked && emit('loaded', list),
      (e) => mine === asked && (loadError.value = (e instanceof Error && e.message) || 'The camera did not list its events'),
    )
    .finally(() => mine === asked && (loading.value = false))
}

const open = ref(false)
const query = ref('')
const active = ref(0)
const input = ref<HTMLInputElement>()
const list = ref<HTMLElement>()
const opener = ref<HTMLButtonElement>()

const matches = computed(() => {
  const words = query.value.toLowerCase().split(/\s+/).filter(Boolean)
  return props.conditions.filter((c) => {
    const text = `${c.group} ${c.label} ${c.id}`.toLowerCase()
    return words.every((w) => text.includes(w))
  })
})

// Groups in the order the camera gave them; `index` is the position in `matches`, for the keyboard.
const groups = computed(() => {
  const out: { name: string; items: { c: Condition; index: number }[] }[] = []
  matches.value.forEach((c, index) => {
    let g = out.find((x) => x.name === c.group)
    if (!g) out.push((g = { name: c.group, items: [] }))
    g.items.push({ c, index })
  })
  return out
})

watch(query, () => (active.value = 0))

function show() {
  query.value = ''
  const i = props.conditions.findIndex((c) => c.id === props.modelValue)
  active.value = Math.max(0, i)
  open.value = true
  reload()
  nextTick(() => {
    input.value?.focus()
    scrollActive()
  })
}

function close() {
  open.value = false
  nextTick(() => opener.value?.focus())
}

function choose(c: Condition | undefined) {
  if (!c) return
  emit('update:modelValue', c.id)
  close()
}

function scrollActive() {
  nextTick(() => list.value?.querySelector('.active')?.scrollIntoView({ block: 'nearest' }))
}

function onKey(e: KeyboardEvent) {
  const n = matches.value.length
  if (e.key === 'Escape') {
    e.stopPropagation() // close the dialog, not the panel behind it
    close()
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    if (n) active.value = (active.value + (e.key === 'ArrowDown' ? 1 : -1) + n) % n
    scrollActive()
  } else if (e.key === 'Enter') {
    e.preventDefault()
    choose(matches.value[active.value])
  }
}

// Keep focus inside the dialog while it is open.
function trap(e: FocusEvent) {
  if (open.value && e.target instanceof Node && !document.querySelector('.trg-sheet')?.contains(e.target)) input.value?.focus()
}
document.addEventListener('focusin', trap)
onBeforeUnmount(() => document.removeEventListener('focusin', trap))
</script>

<template>
  <button ref="opener" type="button" class="sel trg" :class="{ placeholder: !current }" aria-haspopup="dialog" :aria-expanded="open" aria-label="Trigger" @click="show">
    <span>{{ current ? current.label : conditions.length ? 'Pick an event' : 'No events' }}</span>
    <Icon name="search" />
  </button>
  <Teleport to="body">
    <div v-if="open" class="trg-back" @pointerdown.self="close">
      <div class="trg-sheet" role="dialog" aria-modal="true" aria-label="Pick the event that triggers the rule" @keydown="onKey">
        <div class="trg-head">
          <button class="round" aria-label="Close" @click="close"><Icon name="close" /></button>
          <span class="trg-title">Trigger</span>
          <span class="trg-count">
            <Icon v-if="loading" name="spinner" class="trg-spin" />{{ loading ? 'Reading the camera…' : `${matches.length} of ${conditions.length}` }}
          </span>
        </div>
        <div class="trg-search">
          <Icon name="search" />
          <input
            ref="input" v-model="query" type="search" placeholder="Search events, e.g. motion, input, schedule" autocomplete="off" spellcheck="false"
            role="combobox" aria-controls="trg-list" aria-autocomplete="list" :aria-activedescendant="matches.length ? `trg-${active}` : undefined"
          />
        </div>
        <p v-if="loadError" class="trg-error" role="alert"><Icon name="warn" />{{ loadError }}. Showing the events read earlier.</p>
        <div id="trg-list" ref="list" class="trg-list" role="listbox" aria-label="Events">
          <p v-if="!matches.length" class="trg-empty">{{ conditions.length ? `No event matches “${query}”` : loading ? 'Reading the camera…' : 'This camera offers no events' }}</p>
          <template v-for="g in groups" :key="g.name">
            <div class="trg-group" role="presentation">{{ g.name }}</div>
            <div
              v-for="{ c, index } in g.items" :id="`trg-${index}`" :key="c.id" class="opt" :class="{ active: index === active }"
              role="option" :aria-selected="c.id === modelValue" :title="c.id" @click="choose(c)" @pointerenter="active = index"
            >
              <span>{{ c.label }}</span>
              <span class="trg-tags">
                <span v-if="!c.stateful" class="trg-tag" title="Has no on/off state: it can start a recording, not hold one">Starts only</span>
                <Icon v-if="c.id === modelValue" name="check" />
              </span>
            </div>
          </template>
        </div>
      </div>
    </div>
  </Teleport>
</template>
