<script setup lang="ts">
import { Moon, Sun } from '@lucide/vue'
import { onMounted, onUnmounted, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { home } from '@/i18n/home'
import { useLocale } from '@/i18n/locale'

const text = home[useLocale()]
const storageKey = 'hakolink-appearance'
const ready = ref(false)

function applyPreference(value: string | null) {
  const root = document.documentElement
  if (value === 'light' || value === 'dark') root.dataset.theme = value
  else delete root.dataset.theme
  document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]')!.content =
    root.dataset.theme ?? 'light dark'
}

function toggleAppearance() {
  const system = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  const current = document.documentElement.dataset.theme ?? system
  const target = current === 'dark' ? 'light' : 'dark'
  const override = target === system ? null : target
  applyPreference(override)
  try {
    if (override) localStorage.setItem(storageKey, override)
    else localStorage.removeItem(storageKey)
  } catch (error) {
    // Browsers can deny preference storage. The selected theme still applies to this page.
    if (!(error instanceof DOMException)) throw error
  }
}

function syncTabs(event: StorageEvent) {
  if (event.key === storageKey || event.key === null) applyPreference(event.newValue)
}

onMounted(() => {
  ready.value = true
  window.addEventListener('storage', syncTabs)
})
onUnmounted(() => window.removeEventListener('storage', syncTabs))
</script>

<template>
  <Button
    v-if="ready"
    type="button"
    variant="ghost"
    size="icon"
    class="toolbar-button appearance-toggle"
    @click="toggleAppearance"
  >
    <span class="in-light">
      <Moon aria-hidden="true" /><span class="sr-only">{{ text.dark }}</span>
    </span>
    <span class="in-dark">
      <Sun aria-hidden="true" /><span class="sr-only">{{ text.light }}</span>
    </span>
  </Button>
</template>
