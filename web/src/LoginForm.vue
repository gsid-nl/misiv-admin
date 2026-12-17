<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Card, CardContent } from '@/components/ui/card'
import FormField from './components/FormField.vue'
import Notice from './components/Notice.vue'
import ThemeSwitch from './ThemeSwitch.vue'
import { login, session } from './api'

// Log in with a user of misiv-admin (misiv-admin user:add NAME).

const name = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    session.value = await login(name.value.trim(), password.value)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    password.value = ''
    busy.value = false
  }
}
</script>

<template>
  <main class="grid min-h-dvh place-items-center px-4 py-8">
    <ThemeSwitch class="fixed top-4 right-4" />
    <div class="grid w-full max-w-sm gap-7">
      <h1 class="text-center text-2xl font-semibold">Misiv <span class="text-primary">admin</span></h1>
      <Card>
        <CardContent>
          <form class="grid gap-4" @submit.prevent="submit">
            <FormField label="User name">
              <Input v-model="name" name="username" autocomplete="username" autocapitalize="none" spellcheck="false" required autofocus />
            </FormField>
            <FormField label="Password">
              <Input v-model="password" name="password" type="password" autocomplete="current-password" required />
            </FormField>
            <Button type="submit" class="w-full" :disabled="busy">{{ busy ? 'Checking…' : 'Log in' }}</Button>
            <Notice v-if="error" kind="bad">{{ error }}</Notice>
          </form>
        </CardContent>
      </Card>
    </div>
  </main>
</template>
