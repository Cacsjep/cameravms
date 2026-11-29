<script setup lang="ts">
defineProps<{ name: 'config' | 'views' | 'plus' | 'close' | 'trash' | 'back' | 'chevron' | 'down' | 'eye' | 'eye-off' | 'sd' | 'share' | 'clock' | 'infinity' | 'rec' | 'warn' | 'check' | 'pause' | 'play' | 'prev' | 'next' | 'camera' | 'search' | 'refresh' | 'theme' | 'aspect' | 'grid' }>()
</script>

<template>
  <svg v-if="name === 'config'" aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
    <path d="M4 7h9M19 7h1M4 17h1M11 17h9" /><circle cx="16" cy="7" r="2.5" /><circle cx="8" cy="17" r="2.5" />
  </svg>
  <svg v-else-if="name === 'views'" aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round">
    <rect x="4" y="4" width="9" height="16" rx="2" /><rect x="15.5" y="4" width="4.5" height="6.5" rx="1.5" /><rect x="15.5" y="13.5" width="4.5" height="6.5" rx="1.5" />
  </svg>
  <svg v-else-if="name === 'plus'" aria-hidden="true" width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
    <path d="M9 2v14M2 9h14" />
  </svg>
  <svg v-else-if="name === 'close'" aria-hidden="true" width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
    <path d="M2 2l8 8M10 2l-8 8" />
  </svg>
  <svg v-else-if="name === 'trash'" aria-hidden="true" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
    <path d="M3.5 5.5h13M8 5.5V3.8h4v1.7M5.5 5.5l.7 10.7h7.6l.7-10.7M8.5 8.5v5M11.5 8.5v5" />
  </svg>
  <svg v-else-if="name === 'back'" aria-hidden="true" width="8" height="14" viewBox="0 0 8 14" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
    <path d="M7 1L1 7l6 6" />
  </svg>
  <svg v-else-if="name === 'chevron'" aria-hidden="true" width="8" height="14" viewBox="0 0 8 14" fill="none" stroke="#8e8e93" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
    <path d="M1 1l6 6-6 6" />
  </svg>
  <svg v-else-if="name === 'down'" aria-hidden="true" width="14" height="8" viewBox="0 0 14 8" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
    <path d="M1 1l6 6 6-6" />
  </svg>
  <svg v-else-if="name === 'eye'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <path d="M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8s-2.4 4.5-6.5 4.5S1.5 8 1.5 8z" /><circle cx="8" cy="8" r="2" />
  </svg>
  <svg v-else-if="name === 'eye-off'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <path d="M6.5 3.7A6.3 6.3 0 0 1 8 3.5c4.1 0 6.5 4.5 6.5 4.5a11 11 0 0 1-1.7 2.2M10.8 11.7A5.8 5.8 0 0 1 8 12.5C3.9 12.5 1.5 8 1.5 8a11 11 0 0 1 2.9-3.3M2.5 2.5l11 11" />
  </svg>
  <svg v-else-if="name === 'sd'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <path d="M4 2h5.5L13 5.5V13a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1z" /><path d="M5.8 2.2v2.6M8 2.2v2.6" />
  </svg>
  <svg v-else-if="name === 'share'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <rect x="2" y="2.5" width="12" height="5.5" rx="1.5" /><path d="M4.6 5.3h.1M8 8v3M3 13.2h10" /><circle cx="8" cy="13.2" r="1.3" fill="currentColor" stroke="none" />
  </svg>
  <svg v-else-if="name === 'clock'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <circle cx="8" cy="8" r="6" /><path d="M8 4.6V8l2.3 1.5" />
  </svg>
  <svg v-else-if="name === 'infinity'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <path d="M5 10.4C3.6 10.4 2.5 9.3 2.5 8S3.6 5.6 5 5.6c2.6 0 3.4 4.8 6 4.8 1.4 0 2.5-1.1 2.5-2.4S12.4 5.6 11 5.6c-2.600 0-3.400 4.800-6 4.800z" />
  </svg>
  <svg v-else-if="name === 'rec'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <circle cx="8" cy="8" r="6" /><circle cx="8" cy="8" r="2.4" fill="currentColor" stroke="none" />
  </svg>
  <svg v-else-if="name === 'warn'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
    <path d="M8 2.2L14.3 13H1.7z" /><path d="M8 6.4v3.2M8 11.3v.1" />
  </svg>
  <svg v-else-if="name === 'check'" aria-hidden="true" width="16" height="12" viewBox="0 0 16 12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
    <path d="M1.5 6.5l4 4 9-9" />
  </svg>
  <svg v-else-if="name === 'pause'" aria-hidden="true" width="12" height="14" viewBox="0 0 12 14">
    <rect x="1" y="1" width="3.5" height="12" rx="1" fill="currentColor" /><rect x="7.5" y="1" width="3.5" height="12" rx="1" fill="currentColor" />
  </svg>
  <svg v-else-if="name === 'play'" aria-hidden="true" width="12" height="14" viewBox="0 0 12 14">
    <path d="M2 1.2v11.6a.6.6 0 0 0 .9.5l9-5.8a.6.6 0 0 0 0-1L2.9.7A.6.6 0 0 0 2 1.2z" fill="currentColor" />
  </svg>
  <svg v-else-if="name === 'prev'" aria-hidden="true" width="16" height="14" viewBox="0 0 16 14">
    <rect x="1" y="1" width="2" height="12" rx="1" fill="currentColor" /><path d="M14 1.5v11L5 7z" fill="currentColor" />
  </svg>
  <!-- "cctv" from Lucide (ISC licence). -->
  <svg v-else-if="name === 'camera'" aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
    <path d="M16.75 12h3.632a1 1 0 0 1 .894 1.447l-2.034 4.069a1 1 0 0 1-1.708.134l-2.124-2.97" /><path d="M17.106 9.053a1 1 0 0 1 .447 1.341l-3.106 6.211a1 1 0 0 1-1.342.447L3.61 12.3a2.92 2.92 0 0 1-1.3-3.91L3.69 5.6a2.92 2.92 0 0 1 3.92-1.3z" /><path d="M2 19h3.76a2 2 0 0 0 1.8-1.1L9 15" /><path d="M2 21v-4" /><path d="M7 9h.01" />
  </svg>
  <svg v-else-if="name === 'search'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round">
    <circle cx="7" cy="7" r="4.5" /><path d="M10.4 10.4L14 14" />
  </svg>
  <svg v-else-if="name === 'refresh'" aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
    <path d="M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2.5v2.8h-2.8" />
  </svg>
  <svg v-else-if="name === 'theme'" aria-hidden="true" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round">
    <circle cx="10" cy="10" r="7" /><path d="M10 3a7 7 0 0 1 0 14z" fill="currentColor" stroke="none" />
  </svg>
  <svg v-else-if="name === 'aspect'" aria-hidden="true" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
    <rect x="2.5" y="4" width="15" height="12" rx="2.5" /><path d="M5.8 9.4V7.2H8M14.2 10.6v2.2H12" />
  </svg>
  <svg v-else-if="name === 'grid'" aria-hidden="true" width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round">
    <rect x="3" y="3" width="6" height="6" rx="1.6" /><rect x="11" y="3" width="6" height="6" rx="1.6" /><rect x="3" y="11" width="6" height="6" rx="1.6" /><rect x="11" y="11" width="6" height="6" rx="1.6" />
  </svg>
  <svg v-else aria-hidden="true" width="16" height="14" viewBox="0 0 16 14">
    <rect x="13" y="1" width="2" height="12" rx="1" fill="currentColor" /><path d="M2 1.5v11L11 7z" fill="currentColor" />
  </svg>
</template>
