<script setup lang="ts">
import { go } from '../router'

defineProps<{ active: 'devices' | 'views' | 'general' }>()

const tabs = [
  { id: 'devices', label: 'Devices' },
  { id: 'views', label: 'Views' },
  { id: 'general', label: 'General' },
] as const
</script>

<template>
  <div class="notch bc">
    <div class="seg" role="group" aria-label="Configuration">
      <button v-for="t in tabs" :key="t.id" :class="{ on: active === t.id }" @click="go('config', t.id)">{{ t.label }}</button>
    </div>
  </div>
</template>
