<script setup lang="ts">
// "Create new", in two steps: the content TYPE is chosen HERE (step 1, cards from the
// active profile of the space, not in the nav), then title + auto slug (step 2) →
// the editor.
import { GTButton, GTIcon } from '@grundtone/vue'
import { atLeast } from '~/utils/workspace'
import type { StudioIcon } from '~/utils/icons'
import { errorText } from '~/utils/errorText'

const { t } = useT()
const { schema, createDocument, listDocuments } = useResonans()
const { activeId } = useSpaces()
const ws = useWorkspace()
const shell = useShell()
const cfgPub = useRuntimeConfig().public
// With no space context (no active space and no dev tenant) the API would answer
// 403, so send the user to the Spaces landing page instead.
if (!activeId.value && !(cfgPub.devTenant as string)) {
  navigateTo('/')
}

const { data: sch } = await useAsyncData('content-new-schema', () => schema())

const typeMeta = computed<Record<string, { label: string; desc: string; icon: StudioIcon }>>(() => ({
  page: { label: t('Page'), desc: t('A standalone page: marketing, about us, front page sections.'), icon: 'app-window' },
  post: { label: t('Post'), desc: t('A blog post: author, category, date.'), icon: 'file-text' },
  course: { label: t('Course'), desc: t('A course: a container for modules.'), icon: 'book-open' },
  module: { label: t('Module'), desc: t('A chapter or sequence inside a course.'), icon: 'folder' },
  lesson: { label: t('Lesson'), desc: t('One lesson: the teaching content itself.'), icon: 'file' },
  quiz: { label: t('Quiz'), desc: t('Questions with answer options, referenced from lessons.'), icon: 'help-circle' },
  resource: { label: t('Resource'), desc: t('Download or file material for lessons.'), icon: 'external-link' },
}))

const step = ref<1 | 2>(1)
const chosen = ref('')
const title = ref('')
const slug = ref('')
const slugTouched = ref(false)
const busy = ref(false)
const err = ref('')

async function choose(typ: string) {
  // A singleton type has one document at a fixed slug: open it, or create it
  // straight away; there is no title or slug to choose.
  const dt = sch.value?.docTypes.find((d) => d.type === typ)
  if (dt?.singleton) {
    try {
      const existing = (await listDocuments(typ))[0]
      const d = existing ?? (await createDocument({ type: typ, slug: dt.slug ?? '', title: typ }))
      navigateTo(`/${d.type}/${d.id}`)
    } catch (e) {
      err.value = t('Could not create: {message}', { message: errorText(t, e) })
    }
    return
  }
  chosen.value = typ
  step.value = 2
}

watch(title, (t) => {
  if (!slugTouched.value) slug.value = documentSlug(t)
})

async function submit() {
  if (!title.value.trim() || !slug.value.trim() || busy.value) return
  busy.value = true
  err.value = ''
  try {
    const d = await createDocument({ type: chosen.value, slug: slug.value, title: title.value.trim() })
    navigateTo(`/${d.type}/${d.id}`)
  } catch (e) {
    err.value = t('Could not create: {message}', { message: errorText(t, e) })
    busy.value = false
  }
}
</script>

<template>
  <div style="max-width: 640px">
    <NuxtLink to="/content" class="cn__back"><GTIcon name="arrow-left" size="sm" /> {{ t('Back to Content') }}</NuxtLink>
    <h1 style="margin: 10px 0 4px; font-size: 32px; font-weight: 600">{{ t('Create new') }}</h1>

    <!-- Nothing to choose from yet (US-R111) -->
    <template v-if="sch && !sch.docTypes.length">
      <p>{{ t('This project has no content types yet') }}</p>
      <template v-if="atLeast(ws.role.value, 'admin')">
        <p class="rz-field__hint">{{ t('Add a content type in Components first.') }}</p>
        <GTButton variant="primary" @click="shell.openSection('components')">{{ t('Open Components') }}</GTButton>
      </template>
      <p v-else class="rz-field__hint">{{ t('Ask an administrator of the project to add one.') }}</p>
    </template>

    <!-- Step 1: choose a content type -->
    <template v-else-if="step === 1">
      <p class="rz-field__hint" style="margin: 0 0 18px">{{ t('Choose which type of content you want to create.') }}</p>
      <div class="cn__grid">
        <button
          v-for="dt in sch?.docTypes || []"
          :key="dt.type"
          type="button"
          class="cn__card"
          @click="choose(dt.type)"
        >
          <GTIcon :name="typeMeta[dt.type]?.icon ?? 'box'" size="md" />
          <strong>{{ typeMeta[dt.type]?.label || dt.type }}</strong>
          <span class="cn__desc">{{ typeMeta[dt.type]?.desc || t('{n} fields', { n: dt.fields.length }) }}</span>
        </button>
      </div>
      <p v-if="err" class="rz-field__hint" style="color: var(--rz-danger); margin-top: 8px">{{ err }}</p>
    </template>

    <!-- Step 2: title + slug -->
    <template v-else>
      <p class="rz-field__hint" style="margin: 0 0 18px">
        {{ t('New') }} <strong>{{ typeMeta[chosen]?.label || chosen }}</strong> —
        <button type="button" class="cn__switch" @click="step = 1">{{ t('change type') }}</button>
      </p>
      <label class="rz-field__label" for="cn-title">{{ t('Title') }} <span style="color: var(--rz-danger)">*</span></label>
      <input id="cn-title" v-model="title" class="rz-input" :placeholder="t('My new title')" @keydown.enter="submit" />
      <label class="rz-field__label" for="cn-slug" style="margin-top: 12px">{{ t('Slug') }}</label>
      <input
        id="cn-slug"
        v-model="slug"
        class="rz-input"
        style="font-family: var(--rz-font-mono, monospace)"
        @input="slugTouched = true"
        @keydown.enter="submit"
      />
      <p class="rz-field__hint" style="margin-top: 4px">{{ t('The URL name, generated automatically from the title.') }}</p>
      <button class="rz-btn rz-btn--primary" style="width: 100%; margin-top: 18px; padding: 11px" :disabled="!title.trim() || !slug.trim() || busy" @click="submit">
        {{ busy ? t('Creating…') : t('Create and open editor') }}
      </button>
      <p v-if="err" class="rz-field__hint" style="color: var(--rz-danger); margin-top: 8px">{{ err }}</p>
    </template>
  </div>
</template>

<style scoped>
.cn__back {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-family: var(--rz-font-mono, ui-monospace, monospace);
  font-size: 11.5px;
  color: var(--rz-text-muted, #5c636a);
}
.cn__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 12px;
}
.cn__card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: flex-start;
  text-align: left;
  background: var(--rz-raised, #fff);
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 10px;
  padding: 14px 15px;
  cursor: pointer;
  font-family: inherit;
  color: inherit;
}
.cn__card:hover {
  border-color: var(--rz-primary, #dc3545);
  box-shadow: var(--rz-shadow-sm, 0 1px 2px rgba(26, 26, 46, 0.06));
}
.cn__card strong {
  font-size: 14px;
}
.cn__desc {
  font-size: 12px;
  color: var(--rz-text-muted, #5c636a);
  line-height: 1.45;
}
.cn__switch {
  background: none;
  border: 0;
  color: var(--rz-primary, #dc3545);
  cursor: pointer;
  font-family: inherit;
  font-size: inherit;
  padding: 0;
}
.rz-field__label {
  display: block;
  margin-bottom: 5px;
}
</style>
