<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import Icon from './Icon.vue'

// One text or number field as a strip: label, input in its pocket, and the error underneath when there is one.
const props = defineProps<{
  label: string
  modelValue: string | number
  type?: 'text' | 'password' | 'number'
  icon?: 'name' | 'address' | 'port' | 'user' | 'password' | 'time'
  error?: string
  autocomplete?: string
}>()

const emit = defineEmits<{ 'update:modelValue': [value: string | number]; blur: [] }>()

const glyph = { name: 'tag', address: 'web', port: 'lock', user: 'user', password: 'key', time: 'clock' } as const

const id = useId()
// A password can be shown while its field has focus; it is hidden again as soon as focus leaves.
const focused = ref(false)
const reveal = ref(false)
function onBlur() {
  focused.value = false
  reveal.value = false
  emit('blur')
}
const shown = computed(() => (typeof props.modelValue === 'number' && Number.isNaN(props.modelValue) ? '' : String(props.modelValue)))

function onInput(e: Event) {
  const raw = (e.target as HTMLInputElement).value
  // An empty number field becomes NaN, so "required" can tell it apart from 0.
  emit('update:modelValue', props.type === 'number' ? (raw.trim() === '' ? NaN : Number(raw)) : raw)
}
</script>

<template>
  <div class="field" :class="{ bad: !!error }">
    <label class="row">{{ label }}
      <span class="pocket fill">
        <input
          :value="shown" :type="type === 'password' && !reveal ? 'password' : 'text'" :inputmode="type === 'number' ? 'numeric' : undefined"
          :data-icon="type === 'password' && focused ? undefined : icon" :class="{ eyed: type === 'password' && focused }" :autocomplete="autocomplete ?? 'off'" spellcheck="false"
          :aria-invalid="!!error" :aria-describedby="error ? id : undefined"
          @input="onInput" @focus="focused = true" @blur="onBlur"
        />
        <span v-if="icon && !(type === 'password' && focused)" class="ficon"><Icon :name="glyph[icon]" /></span>
        <button
          v-if="type === 'password' && focused" type="button" class="eye" tabindex="-1"
          :aria-label="reveal ? 'Hide password' : 'Show password'" :aria-pressed="reveal"
          @pointerdown.prevent="reveal = !reveal"
        >
          <Icon :name="reveal ? 'eye-off' : 'eye'" />
        </button>
      </span>
    </label>
    <p v-if="error" :id="id" class="err" role="alert">{{ error }}</p>
  </div>
</template>
