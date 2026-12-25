<script setup lang="ts">
// Keyboard shortcuts (US-R106): the list, with keys as this platform writes
// them. Opened from Help, the palette, or ? outside a text field.
import { GTButton, GTKbd, GTModal } from '@grundtone/vue'
import { keyNames } from '~/utils/grundtoneTexts'
import { shortcuts } from '~/utils/shell'

const { t } = useT()
const shell = useShell()
const list = computed(() => shortcuts(t))
const close = () => (shell.dialog.value = null)
</script>

<template>
  <GTModal :open="shell.dialog.value === 'shortcuts'" :title="t('Keyboard shortcuts')" :close-label="t('Close')" @update:open="(v: boolean) => !v && close()">
    <table class="rz-keys">
      <tbody>
        <tr v-for="s in list" :key="s.id">
          <td>{{ s.label }}</td>
          <td class="rz-keys__k">
            <GTKbd :keys="s.keys" :key-names="keyNames(t)" />
          </td>
        </tr>
      </tbody>
    </table>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="close">{{ t('Close') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.rz-keys {
  width: 100%;
  border-collapse: collapse;
}
.rz-keys td {
  height: 36px;
  border-bottom: 1px solid var(--rz-border);
}
.rz-keys tr:last-child td {
  border-bottom: 0;
}
.rz-keys__k {
  text-align: right;
  white-space: nowrap;
}
/* The keycaps stand up here, as in the prototype: an ink outline and a
   step of ink under each key. */
.rz-keys__k :deep(.gt-kbd__key) {
  min-width: 24px;
  padding: 0 6px;
  border-color: var(--rz-ink);
  box-shadow: 0 2px 0 var(--rz-ink);
  color: var(--rz-text);
}
</style>
