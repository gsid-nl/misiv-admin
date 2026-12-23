<script setup lang="ts">
import { ref, watch } from 'vue'
import Segmented from './components/Segmented.vue'
import BlockedPanel from './BlockedPanel.vue'
import HistoryPanel from './HistoryPanel.vue'
import ScanPanel from './ScanPanel.vue'

// Spam: each message as the server judged it (the history of the last days),
// a message to scan and teach the filter with, or the numbers of what was
// blocked per day. The page remembers which.
type View = 'history' | 'scan' | 'blocked'
const KEY = 'misiv-admin-spam'
const stored = localStorage.getItem(KEY)
const view = ref<View>(stored === 'blocked' || stored === 'scan' ? stored : 'history')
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
        { value: 'scan', label: 'Scan' },
        { value: 'blocked', label: 'Blocked per day' },
      ]"
    />
    <HistoryPanel v-if="view === 'history'" />
    <ScanPanel v-else-if="view === 'scan'" />
    <BlockedPanel v-else />
  </div>
</template>
