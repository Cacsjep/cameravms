<script setup lang="ts">
// Every icon in the app is a Material Design Icon (pictogrammers.com, Apache 2.0), bundled from @mdi/js. Nothing is loaded from the network.
import {
  mdiAccountOutline,
  mdiLoading,
  mdiLockOutline,
  mdiOpenInNew,
  mdiAlertOutline,
  mdiAspectRatio,
  mdiCctv,
  mdiCheck,
  mdiChevronDown,
  mdiChevronLeft,
  mdiChevronRight,
  mdiClockOutline,
  mdiClose,
  mdiEyeOffOutline,
  mdiEyeOutline,
  mdiInfinity,
  mdiKeyOutline,
  mdiMagnify,
  mdiNas,
  mdiPause,
  mdiPlay,
  mdiPlus,
  mdiRecordCircleOutline,
  mdiRefresh,
  mdiSd,
  mdiSkipNext,
  mdiSkipPrevious,
  mdiTagOutline,
  mdiThemeLightDark,
  mdiTrashCanOutline,
  mdiTune,
  mdiViewDashboardOutline,
  mdiViewGridOutline,
  mdiWeb,
} from '@mdi/js'

type IconName = 'config' | 'views' | 'plus' | 'close' | 'trash' | 'back' | 'chevron' | 'down' | 'eye' | 'eye-off' | 'sd' | 'share' | 'clock' | 'infinity' | 'rec' | 'warn' | 'check' | 'pause' | 'play' | 'prev' | 'next' | 'camera' | 'search' | 'refresh' | 'theme' | 'aspect' | 'grid' | 'tag' | 'web' | 'user' | 'key' | 'spinner' | 'lock' | 'open'

const paths: Record<IconName, string> = {
  config: mdiTune,
  views: mdiViewDashboardOutline,
  plus: mdiPlus,
  close: mdiClose,
  trash: mdiTrashCanOutline,
  back: mdiChevronLeft,
  chevron: mdiChevronRight,
  down: mdiChevronDown,
  eye: mdiEyeOutline,
  'eye-off': mdiEyeOffOutline,
  sd: mdiSd,
  share: mdiNas,
  clock: mdiClockOutline,
  infinity: mdiInfinity,
  rec: mdiRecordCircleOutline,
  warn: mdiAlertOutline,
  check: mdiCheck,
  pause: mdiPause,
  play: mdiPlay,
  prev: mdiSkipPrevious,
  next: mdiSkipNext,
  camera: mdiCctv,
  search: mdiMagnify,
  refresh: mdiRefresh,
  theme: mdiThemeLightDark,
  aspect: mdiAspectRatio,
  grid: mdiViewGridOutline,
  tag: mdiTagOutline,
  web: mdiWeb,
  user: mdiAccountOutline,
  key: mdiKeyOutline,
  spinner: mdiLoading,
  lock: mdiLockOutline,
  open: mdiOpenInNew,
}
// Icons that sit inside text lines and fields are a little smaller than the ones in buttons.
const small: IconName[] = ['eye', 'eye-off', 'sd', 'share', 'clock', 'infinity', 'rec', 'warn', 'search', 'refresh', 'tag', 'web', 'user', 'key']

const props = defineProps<{ name: IconName; size?: number }>()
const px = () => props.size ?? (small.includes(props.name) ? 18 : 20)
</script>

<template>
  <svg aria-hidden="true" :width="px()" :height="px()" viewBox="0 0 24 24"><path :d="paths[name]" fill="currentColor" /></svg>
</template>
