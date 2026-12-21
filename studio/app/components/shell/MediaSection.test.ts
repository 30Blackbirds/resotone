// The Media overlay's body: one upload entry (US-R276), choosing files for
// whoever asks (US-R290), and what the role lets the library offer.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { plugins, resetNuxt, stubNuxt, stubShell, track } from '~/test/nuxt'

const pickFiles = vi.fn()
vi.mock('~/components/media/MediaLibrary.vue', () => ({
  __esModule: true,
  default: defineComponent({
    props: ['mode', 'kind', 'multiple', 'startUpload', 'canEdit'],
    emits: ['choose', 'cancel'],
    setup(props, { expose }) {
      expose({ pickFiles })
      return () => h('div', { class: 'lib', 'data-mode': props.mode, 'data-edit': String(props.canEdit) })
    },
  }),
}))

stubNuxt()
const role = ref<string | null>('admin')
vi.stubGlobal('useWorkspace', () => ({ role, projectOpen: ref(true) }))
const { useMediaOverlay } = await import('~/composables/useMediaOverlay')
vi.stubGlobal('useMediaOverlay', useMediaOverlay)
const { useShell } = await stubShell()
const MediaSection = (await import('./MediaSection.vue')).default
const Library = (await import('~/components/media/MediaLibrary.vue')).default

const make = () => mount(MediaSection, { global: { plugins: [plugins] } })

beforeEach(() => {
  resetNuxt()
  pickFiles.mockClear()
  role.value = 'admin'
  useMediaOverlay().cancel()
})

describe('the Media overlay body', () => {
  it('browses, and opens the file picker once for an upload asked from New', async () => {
    useShell().uploadRequest.value = 'new_menu'
    const w = make()
    await flushPromises()
    expect(w.get('.lib').attributes('data-mode')).toBe('browse')
    expect(pickFiles).toHaveBeenCalledTimes(1)
    expect(track).toHaveBeenCalledWith('media.upload_started', { entry: 'new_menu' })
    expect(useShell().uploadRequest.value).toBeNull()
  })

  it('takes an upload asked while it is open', async () => {
    make()
    await flushPromises()
    expect(pickFiles).not.toHaveBeenCalled()
    useShell().uploadRequest.value = 'palette'
    await flushPromises()
    expect(pickFiles).toHaveBeenCalledTimes(1)
  })

  it('chooses while someone waits for files, and hands them over', async () => {
    const asked = useMediaOverlay().open({ kind: 'image' })
    const w = make()
    expect(w.get('.lib').attributes('data-mode')).toBe('choose')
    const file = { id: 'a1', mime: 'image/png' }
    w.getComponent(Library).vm.$emit('choose', [file])
    expect(await asked).toEqual([file])
  })

  it.each([
    ['viewer', 'false'],
    ['editor', 'true'],
    [null, 'true'],
  ])('lets a %s change files: %s', (r, can) => {
    role.value = r
    expect(make().get('.lib').attributes('data-edit')).toBe(can)
  })
})
