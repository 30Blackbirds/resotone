// A double-click on a button that closes a dialog acts once and hits nothing
// else. A closing dialog lets clicks through to the page (Grundtone 3.24), so
// the second click would land on what lies under the button: another page in a
// list, a component in the preview. A spot the size of the pointer is therefore
// covered where a dialog was clicked: under the dialog while it is there, and
// for the length of a double-click after it is gone. Clicks anywhere else go through.
// The preview is an iframe, so its clicks can only be stopped by covering it.

/** The longest pause within a double-click; the system default is 500 ms. */
export const DOUBLE_CLICK_MS = 500
const SIZE = 24

/** Watches every click in `doc`; returns what stops it. */
export function guardDoubleClicks(doc: Document): () => void {
  let clear = () => {}

  const cover = (e: MouseEvent) => {
    const dialog = (e.target as Element | null)?.closest?.('.gt-modal')
    // The keyboard and scripts click with no count of clicks, and at no spot.
    if (!dialog?.parentNode || !e.detail) return
    clear()
    const spot = doc.createElement('div')
    spot.dataset.doubleClick = ''
    spot.setAttribute('aria-hidden', 'true')
    Object.assign(spot.style, {
      position: 'fixed',
      left: `${e.clientX - SIZE / 2}px`,
      top: `${e.clientY - SIZE / 2}px`,
      width: `${SIZE}px`,
      height: `${SIZE}px`,
      // As high as the dialog, which comes after it and so lies over it.
      zIndex: 'var(--z-modal-backdrop)',
    })
    // Pressing on it leaves the focus where the dialog gave it back.
    spot.addEventListener('mousedown', (press) => press.preventDefault())
    dialog.before(spot)

    let timer: ReturnType<typeof setTimeout> | undefined
    const closing = new MutationObserver(() => {
      if (dialog.isConnected) return
      closing.disconnect()
      timer = setTimeout(clear, DOUBLE_CLICK_MS)
    })
    closing.observe(dialog.parentNode, { childList: true })
    clear = () => {
      closing.disconnect()
      clearTimeout(timer)
      spot.remove()
      clear = () => {}
    }
  }

  // Before the button's own handler, which may close the dialog at once.
  doc.addEventListener('click', cover, true)
  return () => {
    doc.removeEventListener('click', cover, true)
    clear()
  }
}
