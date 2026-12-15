<script setup lang="ts">
import { useNotificationStore } from './stores/notification'

useNotificationStore()
</script>

<template>
  <RouterView />
</template>
