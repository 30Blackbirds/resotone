// useMediaOverlay — how any part of the editor asks for files from the media
// library (US-R290). The caller awaits open(); the shell's Media overlay shows
// <MediaLibrary mode="choose"> with these options and settles the promise with
// the files chosen, or null when the person cancels.
//
// The state is module-level, so there is one overlay per window. The overlay
// frame belongs to the shell: ShellOverlay opens Media while a choice is open.

import { kindOf } from '~/utils/media'
import type { FileKind, MediaAsset } from '~/utils/media'

export interface MediaPickOptions {
  /** Only files of these kinds can be chosen (none = any). */
  kinds?: FileKind[]
  /** Allow more than one file. */
  multiple?: boolean
  /** Open the upload at once (a field with no file yet). */
  startUpload?: boolean
}

interface OverlayState {
  open: boolean
  options: MediaPickOptions
}

// reactive and readonly are Nuxt auto-imports.
const state = reactive<OverlayState>({ open: false, options: {} })
let settle: ((v: MediaAsset[] | null) => void) | null = null

function finish(value: MediaAsset[] | null) {
  const s = settle
  settle = null
  state.open = false
  state.options = {}
  s?.(value)
}

export function useMediaOverlay() {
  return {
    state: readonly(state),
    /** Opens the library to choose; a second open cancels the first. */
    open(options: MediaPickOptions = {}): Promise<MediaAsset[] | null> {
      if (settle) finish(null)
      state.options = { ...options }
      state.open = true
      return new Promise((resolve) => {
        settle = resolve
      })
    },
    /** The person chose: files outside the asked kind or count are dropped. */
    choose(assets: MediaAsset[]) {
      const { kinds, multiple } = state.options
      let picked = kinds?.length ? assets.filter((a) => kinds.includes(kindOf(a.mime))) : assets
      if (!multiple) picked = picked.slice(0, 1)
      finish(picked)
    },
    cancel() {
      finish(null)
    },
  }
}
