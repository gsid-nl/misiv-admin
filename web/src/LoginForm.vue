<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { KeyRound } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import Notice from './components/Notice.vue'
import ThemeSwitch from './ThemeSwitch.vue'
import { login, makePasskey, passkeyFor, session, type PasskeyFor } from './api'

// Log in with a passkey. With a link of misiv-admin user:add (or user:passkey) in the address
// (#passkey=...), this device makes one first, which logs in too.

const props = defineProps<{ link: string }>()
const emit = defineEmits<{ done: [] }>()

const error = ref('')
const busy = ref(false)
// For whom the link is, and the ceremony the server began for it: it waits five minutes.
const invite = ref<PasskeyFor | null>(null)
let begunAt = 0

async function begin() {
  invite.value = await passkeyFor(props.link)
  begunAt = Date.now()
}

onMounted(async () => {
  if (!props.link) return
  try {
    await begin()
  } catch (e) {
    error.value = (e as Error).message
  }
})

async function run(what: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await what()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

const logIn = () => run(async () => {
  session.value = await login()
})

const make = () => run(async () => {
  if (!invite.value || Date.now() - begunAt > 4 * 60 * 1000) await begin()
  session.value = await makePasskey(invite.value!)
  emit('done')
})
</script>

<template>
  <main class="grid min-h-dvh place-items-center px-4 py-8">
    <ThemeSwitch class="fixed top-4 right-4" />
    <div class="grid w-full max-w-sm gap-7">
      <h1 class="text-center text-2xl font-semibold">Misiv <span class="text-primary">admin</span></h1>
      <Card>
        <CardContent class="grid gap-4">
          <template v-if="link">
            <p class="text-sm">
              <template v-if="invite">Make a passkey for <strong>{{ invite.name }}</strong> on this device. It logs you in from now on; the link works once.</template>
              <template v-else-if="!error">Checking the link…</template>
            </p>
            <Button class="w-full" :disabled="busy || !invite" @click="make"><KeyRound /> {{ busy ? 'Waiting for the passkey…' : 'Make a passkey' }}</Button>
          </template>
          <template v-else>
            <Button class="w-full" :disabled="busy" autofocus @click="logIn"><KeyRound /> {{ busy ? 'Waiting for the passkey…' : 'Log in with a passkey' }}</Button>
            <p class="text-center text-xs text-muted-foreground">No passkey yet? On the server: <code>misiv-admin user:passkey NAME</code> gives a link to make one.</p>
          </template>
          <Notice v-if="error" kind="bad">{{ error }}</Notice>
        </CardContent>
      </Card>
    </div>
  </main>
</template>
