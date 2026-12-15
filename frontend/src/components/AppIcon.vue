<script setup lang="ts">
defineProps<{ name: string; size?: number }>()

const paths: Record<string, string> = {
  bell: 'M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21a2 2 0 0 0 4 0',
  play: 'M8 5.5 19 12 8 18.5z',
  pause: 'M9 5H6v14h3zM18 5h-3v14h3z',
  home: 'm3 10 9-7 9 7v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM9 21v-7h6v7',
  flame: 'M12 22a7 7 0 0 0 7-7c0-3-2-5-3-6 0 3-2 4-2 4 1-5-2-8-5-11 0 5-4 8-4 13a7 7 0 0 0 7 7Z',
  plus: 'M12 5v14M5 12h14',
  user: 'M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  message: 'M21 11.5a8.5 8.5 0 0 1-8.5 8.5 9 9 0 0 1-3.6-.8L3 21l1.8-5.9a9 9 0 0 1-.8-3.6A8.5 8.5 0 0 1 12.5 3h.5a8.5 8.5 0 0 1 8 8z',
  settings: 'M10 3h4l.7 2.3 2 .9 2.2-.9 2 3.5-1.6 1.7v3l1.6 1.7-2 3.5-2.2-.9-2 .9L14 21h-4l-.7-2.3-2-.9-2.2.9-2-3.5 1.6-1.7v-3L3.1 8.8l2-3.5 2.2.9 2-.9zM15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z',
  search: 'M21 21l-4.3-4.3M18 11a7 7 0 1 1-14 0 7 7 0 0 1 14 0Z',
  mute: 'M11 5 6 9H3v6h3l5 4zM16 10l5 5m0-5-5 5',
  volume: 'M11 5 6 9H3v6h3l5 4zM15 9a4 4 0 0 1 0 6M18 6a8 8 0 0 1 0 12',
  heart: 'M20.8 8.6c0 4.5-8.8 10-8.8 10s-8.8-5.5-8.8-10a4.7 4.7 0 0 1 8.8-2.3 4.7 4.7 0 0 1 8.8 2.3Z',
  share: 'm14 4 7 7-7 7v-4c-4.7 0-8 1.8-11 5 1-6.3 4.8-10.8 11-11z',
  check: 'm5 12 4 4L19 6',
  up: 'm6 15 6-6 6 6',
  down: 'm6 9 6 6 6-6',
  right: 'm9 6 6 6-6 6',
  back: 'M20 12H4m7 7-7-7 7-7',
  close: 'm6 6 12 12M18 6 6 18',
  film: 'M4 4h16v16H4zm0 5h4m-4 6h4m8-6h4m-4 6h4M8 4v16M16 4v16',
  alert: 'M12 8v4m0 4h.01M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Z',
  expand: 'M14 4h6v6m0-6-6 6M10 20H4v-6m0 6 6-6',
}
</script>

<template>
  <svg
    :width="size ?? 22" :height="size ?? 22" viewBox="0 0 24 24"
    fill="none" stroke="currentColor" stroke-width="1.8"
    stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"
  >
    <path :d="paths[name]" :fill="name === 'play' || name === 'pause' ? 'currentColor' : undefined" />
  </svg>
</template>
