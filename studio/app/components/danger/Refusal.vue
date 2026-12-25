<script setup lang="ts">
// Why a dialog's change was refused. When somebody else changed the thing in
// the meantime, it offers to read it again.
import { GTAlert, GTButton } from '@grundtone/vue'

defineProps<{ error: string; stale: boolean }>()
defineEmits<{ reload: [] }>()
const { t } = useT()
</script>

<template>
  <GTAlert v-if="error" variant="error" role="alert">
    {{ error }}
    <GTButton v-if="stale" variant="link" size="sm" @click="$emit('reload')">{{ t('Reload') }}</GTButton>
  </GTAlert>
</template>
