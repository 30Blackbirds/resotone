// The open project's tags, for the page tree's filter and a page's Info
// (US-R127). Read again when the Tags window closes: they may be other tags.
import { useTags, type Tag } from '~/composables/useTags'

export function useProjectTags() {
  const tags = ref<Tag[]>([])
  const shell = useShell()
  async function load() {
    // Without them there is nothing to filter by or add; the rest works.
    tags.value = await useTags().tags().catch(() => tags.value)
  }
  onMounted(load)
  watch(() => shell.overlay.value, (now, before) => { if (before === 'tags' && now !== 'tags') void load() })
  /** What a tag is called; its name when the project no longer has it. */
  const labelOf = (name: string) => tags.value.find((x) => x.name === name)?.label || name
  return { tags, labelOf }
}
