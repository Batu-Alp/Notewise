<script setup>
const SHAPES = {
  close: 'M5 5l10 10M15 5L5 15',
  settings: 'M3 6h7M14 6h3M3 14h3M10 14h7M12 4v4M8 12v4',
  file: 'M6 2.5h5.5L15 6v11.5H6zM11 2.5V6.5h4',
  video: 'M2.5 5h10v10h-10zM12.5 8.5l5-2.5v8l-5-2.5z',
  trash: 'M4 5.5h12M8 5.5V3.5h4v2M5.5 5.5l.75 11h7.5l.75-11M8.5 8.5v5M11.5 8.5v5',
  copy: 'M7 7h9.5v9.5H7zM13 7V3.5H3.5V13H7',
  download: 'M10 3.5v9M6.5 9.5L10 13l3.5-3.5M4 16.5h12',
  external: 'M8 4.5H4v11.5h11.5V12M11.5 3.5h5v5M16.5 3.5L9.5 10.5',
  back: 'M12 4.5L6.5 10l5.5 5.5',
  check: 'M4.5 10.5l3.5 3.5 7.5-8',
  sound: 'M3.5 13v-3a6.5 6.5 0 0113 0v3M3.5 11.5H6v5H3.5zM14 11.5h2.5v5H14z',
  pin: 'M7 3h6M8 3v5l-2.5 3.5h9L12 8V3M10 11.5V17',
  search: 'M9 3.5a5.5 5.5 0 100 11 5.5 5.5 0 000-11zM13 13l4 4',
}
defineProps({ name: { type: String, required: true } })
</script>

<template>
  <svg class="app-icon" viewBox="0 0 20 20" width="20" height="20" aria-hidden="true">
    <path :d="SHAPES[name]" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
  </svg>
</template>
