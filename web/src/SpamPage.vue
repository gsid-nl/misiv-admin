<script setup lang="ts">
import { ref, watch } from 'vue'
import Segmented from './components/Segmented.vue'
import BlockedPanel from './BlockedPanel.vue'
import HistoryPanel from './HistoryPanel.vue'
import ScanPanel from './ScanPanel.vue'
import SettingsPanel from './SettingsPanel.vue'

// Spam: each message as the server judged it (the history of the last days),
// a message to scan and teach the filter with, the numbers of what was
// blocked per day, or the settings and what the filters learned. The page
// remembers which.
type View = 'history' | 'scan' | 'blocked' | 'settings'
const VIEWS: View[] = ['history', 'scan', 'blocked', 'settings']
const KEY = 'misiv-admin-spam'
const stored = localStorage.getItem(KEY) as View
const view = ref<View>(VIEWS.includes(stored) ? stored : 'history')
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
        { value: 'settings', label: 'Settings' },
      ]"
    />
    <HistoryPanel v-if="view === 'history'" />
    <ScanPanel v-else-if="view === 'scan'" />
    <SettingsPanel v-else-if="view === 'settings'" />
    <BlockedPanel v-else />
  </div>
</template>
