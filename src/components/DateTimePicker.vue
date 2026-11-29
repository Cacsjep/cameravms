<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from './Icon.vue'

// Date and time picker in the app's own style: a month grid and three time fields.
// Every change is applied at once; there is no confirm step. Nothing after `max` can be picked.
const props = defineProps<{ modelValue: number; max: number; anchor: HTMLElement | null }>()
const emit = defineEmits<{ 'update:modelValue': [t: number]; close: [] }>()

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
const DAYS = ['Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa', 'Su']

const sel = computed(() => new Date(props.modelValue))
const view = ref({ y: sel.value.getFullYear(), m: sel.value.getMonth() })
watch(
  () => [sel.value.getFullYear(), sel.value.getMonth()],
  ([y, m]) => (view.value = { y, m }),
)

// Six weeks starting on a Monday, covering the viewed month.
const cells = computed(() => {
  const first = new Date(view.value.y, view.value.m, 1)
  const offset = (first.getDay() + 6) % 7
  return Array.from({ length: 42 }, (_, i) => {
    const d = new Date(view.value.y, view.value.m, 1 - offset + i)
    return {
      d,
      key: d.toDateString(),
      day: d.getDate(),
      other: d.getMonth() !== view.value.m,
      on: d.toDateString() === sel.value.toDateString(),
      disabled: d.getTime() > props.max,
    }
  })
})

const canNext = computed(() => new Date(view.value.y, view.value.m + 1, 1).getTime() <= props.max)

function step(n: number) {
  const d = new Date(view.value.y, view.value.m + n, 1)
  view.value = { y: d.getFullYear(), m: d.getMonth() }
}

const set = (d: Date) => emit('update:modelValue', Math.min(d.getTime(), props.max))

function pickDay(d: Date) {
  const s = sel.value
  set(new Date(d.getFullYear(), d.getMonth(), d.getDate(), s.getHours(), s.getMinutes(), s.getSeconds()))
}

const p2 = (n: number) => String(n).padStart(2, '0')
const parts = computed(() => [sel.value.getHours(), sel.value.getMinutes(), sel.value.getSeconds()])
const limits = [23, 59, 59]
const names = ['Hours', 'Minutes', 'Seconds']

function setPart(i: number, value: number) {
  const v = [...parts.value]
  v[i] = Math.min(limits[i], Math.max(0, Math.floor(value) || 0))
  const s = sel.value
  set(new Date(s.getFullYear(), s.getMonth(), s.getDate(), v[0], v[1], v[2]))
}

function onPartInput(i: number, e: Event) {
  const el = e.target as HTMLInputElement
  const digits = el.value.replace(/\D/g, '').slice(-2)
  if (digits !== '') setPart(i, Number(digits))
}

function onPartKey(i: number, e: KeyboardEvent) {
  if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
  e.preventDefault()
  const n = limits[i] + 1
  setPart(i, (parts.value[i] + (e.key === 'ArrowUp' ? 1 : -1) + n) % n)
}

// Opens above the anchor (the time label sits at the bottom of the screen), or below when there is no room.
const style = computed(() => {
  const r = props.anchor?.getBoundingClientRect()
  if (!r) return {}
  const left = Math.min(window.innerWidth - 300 - 8, Math.max(8, r.left)) + 'px'
  return r.top > 420 ? { left, bottom: window.innerHeight - r.top + 8 + 'px' } : { left, top: r.bottom + 8 + 'px' }
})

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    emit('close')
  }
}
onMounted(() => window.addEventListener('keydown', onKey, true))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey, true))
</script>

<template>
  <Teleport to="body">
    <div class="dtp-back" @pointerdown="emit('close')" />
    <div class="dtp" role="dialog" aria-label="Go to date and time" :style="style">
      <div class="dtp-head">
        <button class="round" aria-label="Previous month" @click="step(-1)"><Icon name="back" /></button>
        <span>{{ MONTHS[view.m] }} {{ view.y }}</span>
        <button class="round" aria-label="Next month" :disabled="!canNext" @click="step(1)"><Icon name="chevron" /></button>
      </div>
      <div class="dtp-grid" aria-hidden="true"><span v-for="d in DAYS" :key="d" class="dow">{{ d }}</span></div>
      <div class="dtp-grid">
        <button
          v-for="c in cells" :key="c.key" class="day" :class="{ on: c.on, other: c.other }" :disabled="c.disabled"
          :aria-label="c.d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })" :aria-pressed="c.on" data-tip=""
          @click="pickDay(c.d)"
        >{{ c.day }}</button>
      </div>
      <div class="dtp-time tabular">
        <template v-for="(v, i) in parts" :key="i">
          <span v-if="i" aria-hidden="true">:</span>
          <input :value="p2(v)" inputmode="numeric" maxlength="3" :aria-label="names[i]" @input="onPartInput(i, $event)" @keydown="onPartKey(i, $event)" @focus="($event.target as HTMLInputElement).select()" />
        </template>
      </div>
    </div>
  </Teleport>
</template>
