<script setup lang="ts">
// Spaces landing page: a card grid of spaces with search, sort and "+ Add Space".
// A space = a tenant; a click enters the space (sets the active tenant).
const { t } = useT()
const { spaces, enter } = useSpaces()

const q = ref('')
const sort = ref<'updated' | 'name'>('updated')

const filtered = computed(() => {
  const list = spaces.value.filter((s) => s.name.toLowerCase().includes(q.value.toLowerCase()))
  return sort.value === 'name'
    ? [...list].sort((a, b) => a.name.localeCompare(b.name))
    : [...list].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
})

const covers = ['cov0', 'cov1', 'cov2', 'cov3']

// Profile badge per space, derived from its content profile: web types only →
// Marketing; LMS types only → LMS; all or mixed → All content. Fetched per space
// with an explicit tenant header, because the landing page is outside any space.
const LMS_TYPES = ['course', 'lesson', 'module', 'quiz', 'resource']
const badges = ref<Record<string, string>>({})
watchEffect(async () => {
  for (const s of spaces.value) {
    if (badges.value[s.id]) continue
    try {
      const st = await $fetch<{ enabledTypes: string[] | null }>('/api/v1/settings', {
        headers: { 'X-Dev-Tenant': s.id },
      })
      const enabled = st.enabledTypes || []
      if (!enabled.length) badges.value[s.id] = t('All content')
      else if (enabled.every((t) => !LMS_TYPES.includes(t))) badges.value[s.id] = t('Marketing')
      else if (enabled.every((t) => LMS_TYPES.includes(t))) badges.value[s.id] = t('LMS')
      else badges.value[s.id] = t('All content')
    } catch {
      badges.value[s.id] = ''
    }
  }
})

async function open(id: string) {
  enter(id)
  navigateTo('/dashboard')
}

function since(iso: string) {
  const days = Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000)
  if (days < 1) return t('Updated today')
  if (days === 1) return t('Updated yesterday')
  return t('Updated {n} days ago', { n: days })
}
</script>

<template>
  <div class="sp">
    <div class="sp__head">
      <h1>{{ t('Spaces') }}</h1>
      <NuxtLink to="/spaces/new" class="rz-btn rz-btn--primary">+ {{ t('Add Space') }}</NuxtLink>
    </div>

    <div class="sp__tools">
      <input v-model="q" class="rz-input sp__search" :placeholder="t('Search spaces…')" />
      <select v-model="sort" class="rz-input sp__sort">
        <option value="updated">{{ t('Sort: Last updated') }}</option>
        <option value="name">{{ t('Sort: Name') }}</option>
      </select>
    </div>

    <div class="sp__label">{{ t('My Spaces') }} · {{ filtered.length }}</div>

    <div class="sp__grid">
      <button
        v-for="(s, i) in filtered"
        :key="s.id"
        type="button"
        class="sp__card"
        @click="open(s.id)"
      >
        <div class="sp__cardtop">
          <strong>{{ s.name }}</strong>
          <span class="sp__dots">⋯</span>
        </div>
        <div class="sp__cover" :class="covers[i % covers.length]" />
        <div class="sp__cardfoot">
          <span class="sp__avatar">{{ s.name.slice(0, 2).toUpperCase() }}</span>
          <span class="sp__meta">{{ since(s.createdAt) }}</span>
          <span class="sp__badges">
            <span v-if="badges[s.id]" class="sp__typebadge">{{ badges[s.id] }}</span>
          </span>
        </div>
      </button>
    </div>

    <p v-if="!filtered.length" class="rz-field__hint">{{ t('No spaces match the search.') }}</p>
  </div>
</template>

<style scoped>
.sp__head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}
.sp__head h1 {
  margin: 0;
  font-size: 32px;
  font-weight: 600;
}
.sp__tools {
  display: flex;
  gap: 10px;
  margin-bottom: 20px;
}
.sp__search {
  flex: 1;
}
.sp__sort {
  width: 220px;
}
.sp__label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--rz-text-muted, #5c636a);
  margin-bottom: 12px;
}
.sp__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 18px;
}
.sp__card {
  background: var(--rz-raised, #fff);
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 12px;
  padding: 14px;
  text-align: left;
  cursor: pointer;
  font-family: inherit;
  color: inherit;
  transition: box-shadow 0.15s ease, border-color 0.15s ease;
}
.sp__card:hover {
  box-shadow: var(--rz-shadow-md, 0 8px 26px rgba(26, 26, 46, 0.1));
}
.sp__cardtop {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
  font-size: 15px;
}
.sp__dots {
  color: var(--rz-text-muted, #5c636a);
}
.sp__cover {
  height: 64px;
  border-radius: 8px;
  margin-bottom: 12px;
}
.cov0 { background: #dc3545; }
.cov1 { background: #c4a359; }
.cov2 { background: #c4a359; }
.cov3 { background: #1b1a2e; }
.sp__cardfoot {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11.5px;
  color: var(--rz-text-muted, #5c636a);
}
.sp__avatar {
  width: 24px;
  height: 24px;
  border-radius: 999px;
  background: #c4a359;
  color: #1b1a2e;
  display: grid;
  place-items: center;
  font-size: 9px;
  font-weight: 600;
}
.sp__meta {
  flex: 1;
}
.sp__typebadge {
  background: var(--rz-primary, #dc3545);
  color: #fff;
  font-size: 9.5px;
  font-weight: 600;
  border-radius: 999px;
  padding: 1px 7px;
}
</style>
