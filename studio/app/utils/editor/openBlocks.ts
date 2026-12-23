/** Opens the closed blocks around a field, so that it can be seen. */
export function openBlocksAround(el: HTMLElement) {
  for (let block = el.closest('.rz-be__block'); block; block = block.parentElement?.closest('.rz-be__block') ?? null) {
    const row = block.querySelector<HTMLElement>('.rz-be__row')
    if (row?.getAttribute('aria-expanded') === 'false') row.click()
  }
}
