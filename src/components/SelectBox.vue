<script setup lang="ts" generic="T extends string | number">
import { computed, nextTick, onBeforeUnmount, ref } from 'vue'
import Icon from './Icon.vue'

// Drop-down in the app's own style, replacing the browser's <select>.
// Full keyboard support: arrows, Home/End, Enter or Space to choose, Esc to close, letters to jump.
type Option = T | { value: T; label: string }

const props = defineProps<{ modelValue: T; options: Option[]; label: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: T] }>()

const items = computed(() => props.options.map((o): { value: T; label: string } => (typeof o === 'object' ? o : { value: o, label: String(o) })))
const current = computed(() => items.value.find((o) => o.value === props.modelValue))

const open = ref(false)
const active = ref(0)
const btn = ref<HTMLElement>()
const pop = ref<HTMLElement>()
const style = ref<Record<string, string>>({})

function place() {
  const r = btn.value!.getBoundingClientRect()
  const height = Math.min(320, items.value.length * 38 + 10)
  const below = window.innerHeight - r.bottom - 12
  const up = below < height && r.top > below
  const max = Math.max(120, (up ? r.top : below) - 6)
  style.value = {
    left: r.left + 'px',
    width: r.width + 'px',
    maxHeight: Math.min(320, max) + 'px',
    ...(up ? { bottom: window.innerHeight - r.top + 6 + 'px' } : { top: r.bottom + 6 + 'px' }),
  }
}

function show() {
  if (open.value) return
  active.value = Math.max(0, items.value.findIndex((o) => o.value === props.modelValue))
  place()
  open.value = true
  window.addEventListener('scroll', onScroll, true)
  window.addEventListener('resize', close)
  nextTick(() => pop.value?.querySelector('.active')?.scrollIntoView({ block: 'nearest' }))
}

// Scrolling the page moves the button away from the list, so it closes; scrolling the list itself
// (wheel, or scrollIntoView on arrow keys) does not.
function onScroll(e: Event) {
  if (e.target instanceof Node && pop.value?.contains(e.target)) return
  close()
}

function close() {
  open.value = false
  window.removeEventListener('scroll', onScroll, true)
  window.removeEventListener('resize', close)
}
onBeforeUnmount(close)

function choose(i: number) {
  const o = items.value[i]
  if (o) emit('update:modelValue', o.value)
  close()
}

function move(to: number) {
  active.value = Math.min(items.value.length - 1, Math.max(0, to))
  nextTick(() => pop.value?.querySelector('.active')?.scrollIntoView({ block: 'nearest' }))
}

function onKey(e: KeyboardEvent) {
  const k = e.key
  if (k === 'Escape') {
    if (!open.value) return
    e.stopPropagation() // close the list, not the panel behind it
    return close()
  }
  if (k === 'ArrowDown' || k === 'ArrowUp') {
    e.preventDefault()
    if (!open.value) return show()
    return move(active.value + (k === 'ArrowDown' ? 1 : -1))
  }
  if (k === 'Home' || k === 'End') {
    if (!open.value) return
    e.preventDefault()
    return move(k === 'Home' ? 0 : items.value.length - 1)
  }
  if (k === 'Enter' || k === ' ') {
    e.preventDefault()
    return open.value ? choose(active.value) : show()
  }
  if (k === 'Tab') return close()
  if (k.length === 1 && /\S/.test(k)) {
    const i = items.value.findIndex((o) => o.label.toLowerCase().startsWith(k.toLowerCase()))
    if (i < 0) return
    if (open.value) move(i)
    else emit('update:modelValue', items.value[i].value)
  }
}
</script>

<template>
  <button
    ref="btn" type="button" class="sel" role="combobox" aria-haspopup="listbox" :aria-expanded="open" :aria-label="label"
    @click="open ? close() : show()" @keydown="onKey" @blur="close"
  >
    <span>{{ current?.label ?? '' }}</span>
    <Icon name="down" />
  </button>
  <Teleport to="body">
    <div v-if="open" ref="pop" class="sel-pop" role="listbox" :aria-label="label" :style="style">
      <div
        v-for="(o, i) in items" :key="String(o.value)" class="opt" :class="{ active: i === active }" role="option" :aria-selected="o.value === modelValue"
        @pointerdown.prevent="choose(i)" @pointerenter="active = i"
      >
        <span>{{ o.label }}</span>
        <Icon v-if="o.value === modelValue" name="check" />
      </div>
    </div>
  </Teleport>
</template>
