// The preview addresses of the open project, read once for the editor and
// Project settings, so what is saved there is in the editor under it at once.
// Null when they could not be read.
export function usePreviewAddresses() {
  const project = useWorkspace().project.value?.id ?? ''
  return useAsyncData(`preview-addresses-${project}`, () => useResonans().previewAddresses().catch(() => null))
}
