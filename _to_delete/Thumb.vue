<script setup lang="ts">
import { computed } from 'vue'
import { hueOf } from '../hue'

// Small still preview of a camera. Fake for now; the real one is a snapshot fetched through the backend.
const props = defineProps<{ id: string; empty?: boolean; portrait?: boolean }>()
const hue = computed(() => hueOf(props.id))
</script>

<template>
  <span class="thumb" :class="{ empty, portrait }" :style="{ '--h': hue }" aria-hidden="true"><i /></span>
</template>

<style scoped>
.thumb {
  display: grid; place-items: center; height: 100%; aspect-ratio: 16 / 9; overflow: hidden;
  border-radius: var(--r) 11px 11px var(--r); background: #1c1c1e;
}
.thumb i {
  height: 100%; aspect-ratio: 16 / 9;
  background:
    radial-gradient(circle at 30% 75%, hsl(calc(var(--h) + 20) 45% 40% / 0.55), transparent 55%),
    radial-gradient(circle at 78% 30%, hsl(calc(var(--h) - 30) 40% 55% / 0.35), transparent 45%),
    linear-gradient(160deg, hsl(var(--h) 22% 17%), hsl(calc(var(--h) + 40) 26% 8%));
}
/* Rotated camera: the whole upright picture, centred, never cropped. */
.thumb.portrait i { aspect-ratio: 9 / 16; }
.thumb.empty { background: var(--group); opacity: 0.5; }
.thumb.empty i { display: none; }
</style>
