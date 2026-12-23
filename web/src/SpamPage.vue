<script setup lang="ts">
import { ref, watch } from 'vue'
import Segmented from './components/Segmented.vue'
import BlockedPanel from './BlockedPanel.vue'
import HistoryPanel from './HistoryPanel.vue'

// Spam: each message as the server judged it (the history of the last days),
// or the numbers of what was blocked per day. The page remembers which.
type View = 'history' | 'blocked'
const KEY = 'misiv-admin-spam'
const view = ref<View>(localStorage.getItem(KEY) === 'blocked' ? 'blocked' : 'history')
watch(view, (v) => localStorage.setItem(KEY, v))
</script>

<template>
  <div class="grid gap-6">
    <Segmented
      v-model="view"
      aria-label="Spam"
      class="w-fit"
      :options="[
        { value: 'history', label: 'History' },
        { value: 'blocked', label: 'Blocked per day' },
      ]"
    />
    <HistoryPanel v-if="view === 'history'" />
    <BlockedPanel v-else />
  </div>
</template>
