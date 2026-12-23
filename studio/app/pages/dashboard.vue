<script setup lang="ts">
// Space dashboard: the overview on entering a space. Info bar (environment, region,
// profile), stat tiles with REAL numbers from the API, and recent activity (most
// recently updated documents across types).
import { GTIcon } from '@grundtone/vue'
import type { Document } from '~/composables/useResonans'
import { documentTitle } from '~/utils/fieldLayout'

const { t, locale } = useT()
const { active } = useSpaces()
const auth = useAuth()
const { schema, listDocuments, getSettings } = useResonans()

const { data, pending } = await useAsyncData('dashboard', async () => {
  const [sch, settings] = await Promise.all([
    schema(),
    getSettings().catch(() => ({ enabledTypes: [], allTypes: [] as string[] })),
  ])
  const types = sch.docTypes.map((d) => d.type)
  const perType = await Promise.all(
    types.map(async (t) => ({ type: t, docs: await listDocuments(t).catch(() => [] as Document[]) })),
  )
  const allDocs = perType.flatMap((p) => p.docs)
  const recent = [...allDocs]
    .sort((a, b) => (b.updatedAt || '').localeCompare(a.updatedAt || ''))
    .slice(0, 8)
    // Named by the type's title field when it has one (US-R240).
    .map((d) => ({ ...d, title: documentTitle(d, sch.docTypes.find((x) => x.type === d.type)?.fields) }))
  return {
    types,
    blocks: sch.blocks.length,
    enabledCount: (settings.enabledTypes?.length ?? 0) || settings.allTypes.length || sch.docTypes.length,
    allCount: settings.allTypes.length || sch.docTypes.length,
    perType: perType.map((p) => ({ type: p.type, count: p.docs.length })),
    total: allDocs.length,
    published: allDocs.filter((d) => d.status === 'published').length,
    recent,
    lastUpdated: recent[0]?.updatedAt || null,
  }
})

const tiles = computed(() => {
  if (!data.value) return []
  const d = data.value
  return [
    { label: t('Documents'), value: d.total, sub: t('{n} published', { n: d.published }), icon: 'file-text', bg: 'var(--rz-bg-subtle)' },
    { label: t('Content types'), value: `${d.enabledCount} / ${d.allCount}`, sub: t('active in the profile'), icon: 'layout-grid', bg: 'var(--rz-bg-subtle)' },
    { label: t('Block library'), value: d.blocks, sub: t('blocks available'), icon: 'box', bg: 'var(--rz-bg-subtle)' },
    ...d.perType.filter((p) => p.count > 0).slice(0, 5).map((p) => ({
      label: p.type.charAt(0).toUpperCase() + p.type.slice(1),
      value: p.count,
      sub: t('documents'),
      icon: 'file',
      bg: 'var(--rz-bg-subtle)',
    })),
  ]
})

function fmt(iso?: string | null) {
  return iso ? new Date(iso).toLocaleString(locale, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }) : '—'
}
</script>

<template>
  <div class="db" style="max-width: 880px">
    <div class="db__head">
      <div>
        <h1>{{ active?.name || t('Space') }}</h1>
        <p class="rz-field__hint" style="margin: 2px 0 0">
          {{ t('Last updated {date}', { date: fmt(data?.lastUpdated) }) }}
        </p>
      </div>
    </div>

    <!-- Info bar -->
    <div class="db__plan">
      <div class="db__planitem"><span>{{ t('Content profile') }}</span><strong>{{ t('{enabled} / {all} types', { enabled: data?.enabledCount ?? 0, all: data?.allCount ?? 0 }) }}</strong></div>
      <div v-if="!auth.enabled.value" class="db__planitem"><span>{{ t('Tenant') }}</span><strong style="font-family: var(--rz-font-mono); font-size: 12px">{{ (active?.id || '').slice(0, 8) }}…</strong></div>
      <NuxtLink to="/settings" class="db__upgrade">{{ t('Settings') }}</NuxtLink>
    </div>

    <p v-if="pending" class="rz-field__hint">{{ t('Fetching overview…') }}</p>

    <!-- Stat tiles -->
    <div class="db__tiles">
      <div v-for="t in tiles" :key="t.label" class="db__tile">
        <span class="db__tileic" :style="{ background: t.bg }"><GTIcon :name="t.icon" size="sm" /></span>
        <div>
          <div class="db__tilelabel">{{ t.label }}</div>
          <div class="db__tilevalue">{{ t.value }}</div>
          <div class="db__tilesub">{{ t.sub }}</div>
        </div>
      </div>
    </div>

    <!-- Activity -->
    <div class="db__activity">
      <h2>{{ t('Activity') }}</h2>
      <p v-if="!data?.recent.length" class="rz-field__hint">{{ t('No documents yet. Create your first from the menu on the left.') }}</p>
      <NuxtLink v-for="d in data?.recent || []" :key="d.id" :to="`/${d.type}/${d.id}`" class="db__row">
        <span class="rz-chip">{{ d.type }}</span>
        <span class="db__rowtitle">{{ d.title }}</span>
        <span class="rz-chip" :style="d.status === 'published' ? 'color: var(--rz-success)' : ''">{{ d.status }}</span>
        <span class="db__rowtime">{{ fmt(d.updatedAt) }}</span>
      </NuxtLink>
    </div>
  </div>
</template>

<style scoped>
.db__head h1 {
  margin: 0;
  font-size: 32px;
  font-weight: 600;
}
.db__plan {
  display: flex;
  align-items: center;
  gap: 28px;
  background: var(--rz-primary);
  color: var(--rz-primary-contrast);
  border-radius: 12px;
  padding: 16px 20px;
  margin: 18px 0 20px;
}
.db__planitem {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.db__planitem span {
  font-size: 11px;
  color: color-mix(in srgb, var(--rz-primary-contrast) 60%, transparent);
}
.db__planitem strong {
  font-size: 14px;
}
.db__upgrade {
  margin-left: auto;
  background: var(--rz-primary-contrast);
  color: var(--rz-primary);
  font-weight: 600;
  font-size: 13px;
  padding: 8px 16px;
  border-radius: 8px;
}
.db__tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 14px;
  margin-bottom: 26px;
}
.db__tile {
  display: flex;
  gap: 12px;
  align-items: flex-start;
  background: var(--rz-raised);
  border: 1px solid var(--rz-border);
  border-radius: 10px;
  padding: 14px;
}
.db__tileic {
  width: 34px;
  height: 34px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  color: var(--rz-text);
  flex: none;
}
.db__tilelabel {
  font-size: 12px;
  color: var(--rz-text-muted);
}
.db__tilevalue {
  font-size: 20px;
  font-weight: 600;
  line-height: 1.2;
}
.db__tilesub {
  font-size: 11px;
  color: var(--rz-text-muted);
}
.db__activity h2 {
  font-size: 17px;
  font-weight: 600;
  margin: 0 0 10px;
}
.db__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--rz-border);
  border-radius: 9px;
  margin-bottom: 6px;
  background: var(--rz-raised);
  color: inherit;
  font-size: 13.5px;
}
.db__row:hover {
  border-color: var(--rz-primary);
}
.db__rowtitle {
  font-weight: 600;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.db__rowtime {
  font-size: 11.5px;
  color: var(--rz-text-muted);
  font-family: var(--rz-font-mono);
}
</style>
