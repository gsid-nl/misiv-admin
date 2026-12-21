<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { LogOut } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import Segmented from './components/Segmented.vue'
import ThemeSwitch from './ThemeSwitch.vue'
import LoginForm from './LoginForm.vue'
import OverviewPage from './OverviewPage.vue'
import QueuePage from './QueuePage.vue'
import ClientsPage from './ClientsPage.vue'
import SpamPage from './SpamPage.vue'
import LessorPage from './LessorPage.vue'
import { logout, me, server, session, type Server } from './api'

// The page: the login form, or the header with the pages under it. The page
// that shows is in the address (#queue), so a reload keeps it.

type Page = 'overview' | 'spam' | 'clients' | 'queue' | 'lessormq'
// A link to make a passkey: #passkey=TOKEN, from misiv-admin user:add.
const link = ref(location.hash.startsWith('#passkey=') ? location.hash.slice('#passkey='.length) : '')
function linkUsed() {
  link.value = ''
  history.replaceState(null, '', location.pathname)
}
const fromHash = (): Page => {
  const h = location.hash.slice(1)
  return h === 'spam' || h === 'clients' || h === 'queue' || h === 'lessormq' ? h : 'overview'
}
const page = ref<Page>(fromHash())
watch(page, (p) => history.replaceState(null, '', p === 'overview' ? location.pathname : `#${p}`))
window.addEventListener('hashchange', () => {
  if (location.hash.startsWith('#passkey=')) link.value = location.hash.slice('#passkey='.length)
  page.value = fromHash()
})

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
    <LoginForm v-if="!session || link" :link="link" @done="linkUsed" />
    <div v-else class="min-h-dvh">
      <header class="border-b bg-card">
        <div class="flex w-full flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3 sm:px-6">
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
              { value: 'spam', label: 'Spam' },
              { value: 'clients', label: 'Mail programs' },
              { value: 'queue', label: 'Queue' },
              ...(session.lessormq ? [{ value: 'lessormq' as const, label: 'LessorMQ' }] : []),
            ]"
          />
          <div class="ml-auto flex items-center gap-3">
            <ThemeSwitch />
            <span class="text-sm text-muted-foreground">{{ session.name }}</span>
            <Button variant="ghost" size="sm" @click="out"><LogOut aria-hidden="true" />Log out</Button>
          </div>
        </div>
      </header>
      <main class="w-full px-4 py-6 sm:px-6">
        <QueuePage v-if="page === 'queue'" />
        <ClientsPage v-else-if="page === 'clients'" />
        <SpamPage v-else-if="page === 'spam'" />
        <LessorPage v-else-if="page === 'lessormq' && session.lessormq" />
        <OverviewPage v-else @queue="page = 'queue'" />
      </main>
    </div>
  </template>
</template>
