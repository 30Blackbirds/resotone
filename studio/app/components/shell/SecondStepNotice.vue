<script setup lang="ts">
// Why a role cannot be used without a second sign-in step, and the one way on
// (US-R015): the same words in place of a page, on the overview and in the
// dialog over a page.
import { GTAlert, GTButton, GTStack } from '@grundtone/vue'

const { t } = useT()
const { reason, start } = useSecondStep()
</script>

<template>
  <GTStack gap="md">
    <p class="step__text">{{ t('Your role here can change what the public sees or who has access, so it asks for a second step when you sign in, such as a code from an app.') }}</p>
    <GTAlert v-if="reason === 'own'" variant="warning">
      {{ t("Resotone's own accounts have no second step yet. Sign in with single sign-on instead, or ask an owner for a role that does not need it.") }}
    </GTAlert>
    <template v-else>
      <GTAlert v-if="reason === 'returned'" variant="warning">
        {{ t('You came back without a second step that counts here. A code sent by email may not be enough. Set up an app at your sign-in provider and try again, or ask your administrator.') }}
      </GTAlert>
      <div>
        <GTButton variant="primary" @click="start()">{{ reason === 'returned' ? t('Try again') : t('Continue to sign-in') }}</GTButton>
      </div>
    </template>
  </GTStack>
</template>

<style scoped>
.step__text {
  margin: 0;
  max-width: 60ch;
}
</style>
