<script setup lang="ts">
// Keyboard shortcuts (US-R106): the list, with keys as this platform writes
// them. Opened from Help, the palette, or ? outside a text field.
import { GTButton, GTModal } from '@grundtone/vue'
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
            <ShellKeycap v-for="k in s.keys" :key="k" :k="k" raised />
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
</style>
