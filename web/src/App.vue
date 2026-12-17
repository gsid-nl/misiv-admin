<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { LogOut } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import Segmented from './components/Segmented.vue'
import ThemeSwitch from './ThemeSwitch.vue'
import LoginForm from './LoginForm.vue'
import OverviewPage from './OverviewPage.vue'
import QueuePage from './QueuePage.vue'
import { logout, me, server, session, type Server } from './api'

// The page: the login form, or the header with the pages under it. The page
// that shows is in the address (#queue), so a reload keeps it.

type Page = 'overview' | 'queue'
const fromHash = (): Page => (location.hash === '#queue' ? 'queue' : 'overview')
const page = ref<Page>(fromHash())
watch(page, (p) => history.replaceState(null, '', p === 'overview' ? location.pathname : `#${p}`))
window.addEventListener('hashchange', () => (page.value = fromHash()))

const checked = ref(false)
const info = ref<Server | null>(null)

onMounted(async () => {
  try {
    session.value = await me()
  } catch {
    session.value = null
  }
  checked.value = true
})

watch(session, async (s) => {
  if (!s) return
  try {
    info.value = await server()
  } catch {
    info.value = null
  }
})

async function out() {
  try {
    await logout()
  } finally {
    session.value = null
  }
}
</script>

<template>
  <template v-if="checked">
    <LoginForm v-if="!session" />
    <div v-else class="min-h-dvh">
      <header class="border-b bg-card">
        <div class="mx-auto flex max-w-7xl flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3">
          <div class="min-w-0">
            <div class="font-semibold">Misiv <span class="text-primary">admin</span></div>
            <div v-if="info" class="truncate text-xs text-muted-foreground">
              {{ info.hostname }}, Misiv server {{ info.version }}<template v-if="!info.sends">, does not send</template>
            </div>
          </div>
          <Segmented
            v-model="page"
            aria-label="Page"
            :options="[
              { value: 'overview', label: 'Overview' },
              { value: 'queue', label: 'Queue' },
            ]"
          />
          <div class="ml-auto flex items-center gap-3">
            <ThemeSwitch />
            <span class="text-sm text-muted-foreground">{{ session.name }}</span>
            <Button variant="ghost" size="sm" @click="out"><LogOut aria-hidden="true" />Log out</Button>
          </div>
        </div>
      </header>
      <main class="mx-auto max-w-7xl px-4 py-6">
        <OverviewPage v-if="page === 'overview'" @queue="page = 'queue'" />
        <QueuePage v-else />
      </main>
    </div>
  </template>
</template>
