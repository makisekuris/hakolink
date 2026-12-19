<script setup lang="ts">
import { Check, Languages } from '@lucide/vue'
import { onMounted, onUnmounted, ref, useTemplateRef } from 'vue'
import { home } from '@/i18n/home'
import { languages, rememberLanguage, useLocale, useSiteRoot } from '@/i18n/locale'

const locale = useLocale()
const root = useSiteRoot()
const menu = useTemplateRef<HTMLDetailsElement>('menu')
const suffix = ref('')

function syncLocation() {
  suffix.value = location.search + location.hash
}

function closeOutside(event: Event) {
  if (menu.value?.open && !event.composedPath().includes(menu.value)) menu.value.open = false
}

function dismiss() {
  if (!menu.value?.open) return
  menu.value.open = false
  menu.value.querySelector('summary')!.focus()
}

onMounted(() => {
  syncLocation()
  window.addEventListener('hashchange', syncLocation)
  document.addEventListener('pointerdown', closeOutside)
  document.addEventListener('focusin', closeOutside)
})
onUnmounted(() => {
  window.removeEventListener('hashchange', syncLocation)
  document.removeEventListener('pointerdown', closeOutside)
  document.removeEventListener('focusin', closeOutside)
})
</script>

<template>
  <details ref="menu" class="language-menu" @keydown.esc="dismiss">
    <summary class="toolbar-button" :title="home[locale].language">
      <Languages aria-hidden="true" />
      <span class="sr-only">{{ home[locale].language }}</span>
    </summary>
    <div class="options">
      <a
        v-for="{ code, name, path } in languages"
        :key="code"
        :href="root + path.slice(1) + suffix"
        :lang="code"
        :hreflang="code"
        :aria-current="locale === code ? 'page' : undefined"
        @click="rememberLanguage(code)"
      >
        {{ name }}
        <Check v-if="locale === code" aria-hidden="true" />
      </a>
    </div>
  </details>
</template>

<style scoped>
.language-menu {
  position: relative;
  z-index: 2;
}

summary {
  display: grid;
  place-items: center;
  list-style: none;
}

summary::-webkit-details-marker {
  display: none;
}

.options {
  position: absolute;
  inset: calc(100% + 0.3rem) 0 auto auto;
  width: 9rem;
  padding: 0.25rem;
  background: var(--paper);
  border: 1px solid var(--rule);
  border-radius: 0.75rem;
  box-shadow: 0 6px 24px rgb(0 0 0 / 10%);
}

.options a {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 2.75rem;
  padding-inline: 0.75rem;
  font-size: 0.925rem;
  border-radius: 0.5rem;
}

summary:hover,
[open] summary,
.options a:hover {
  background: var(--hover);
}

.options a[aria-current] {
  color: var(--copper);
  font-weight: 600;
}

.options svg {
  width: 1rem;
}
</style>
