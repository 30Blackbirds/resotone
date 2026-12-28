// A test can click a button in the same millisecond as it was drawn; a person
// cannot. Vue drops such a click when an element outside the button also listens
// for it, as grundtone's dialogs do. It takes the click for the one that drew the
// button, by the time in `_vts`. Every click in a test is therefore later.
// The server's tests run without a window.
if (typeof window !== 'undefined') window.addEventListener('click', (e) => Object.assign(e, { _vts: Infinity }), true)
