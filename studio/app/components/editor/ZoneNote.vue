<script setup lang="ts">
// Whose clock a time is on, under the field it is typed in (US-R227).
import { useTimeZone } from '~/composables/useTimeZone'

const { said } = useTimeZone()
</script>

<template>
  <p class="rz-field__hint zn"><b>{{ said[0] }}</b> {{ said[1] }}<slot /></p>
</template>

<style scoped>
.zn b {
  color: var(--rz-text);
  font-weight: 600;
}
</style>
