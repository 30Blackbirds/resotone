<script setup lang="ts">
// Until the visitor chooses, the site has the theme of their system, which only the browser knows.
// So both buttons are in the page, and CSS shows the one that changes something: no flash, and
// nothing to wait for.
const mode = useThemeMode()
const language = useLanguage()
</script>

<template>
  <div>
    <button type="button" class="theme theme--to-dark" :aria-label="words[language].toDark" @click="mode = 'dark'"><GTIcon name="moon" /></button>
    <button type="button" class="theme theme--to-light" :aria-label="words[language].toLight" @click="mode = 'light'"><GTIcon name="sun" /></button>
  </div>
</template>

<style scoped>
.theme {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.5rem;
  height: 2.5rem;
  border: 0;
  border-radius: var(--radius-md);
  background: none;
  color: var(--color-text);
  cursor: pointer;
}
.theme:hover {
  background: var(--color-surface-alt);
}
.theme--to-light,
:root[data-theme='dark'] .theme--to-dark {
  display: none;
}
:root[data-theme='dark'] .theme--to-light {
  display: inline-flex;
}
@media (prefers-color-scheme: dark) {
  :root:not([data-theme]) .theme--to-dark {
    display: none;
  }
  :root:not([data-theme]) .theme--to-light {
    display: inline-flex;
  }
}
</style>
