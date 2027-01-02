/*
 * Resotone visual-editing bridge (protocol v2).
 *
 * Include it on the frontend's PREVIEW route only:
 *
 *   <script src="https://<resotone>/bridge/v2/resotone-bridge.js"></script>
 *   ResotoneBridge.init({
 *     studioOrigin: 'https://studio.example',   // exact origin, no path
 *     onUpdate: function (envelope) { render(envelope) },
 *   })
 *
 * Mark the page up with four attributes (ResotoneBridge.attrs() spells them):
 *   data-resotone-key="<component _key>"        a component; a click selects
 *                                                the innermost one (US-R112)
 *   data-resotone-component="hero"               its name, shown on the label
 *   data-resotone-path="components.2.heading"    a value, in the delivery
 *                                                envelope's shape
 *   data-resotone-text                           on an element that renders a
 *                                                plain text value: it can be
 *                                                typed into on the page (US-R114).
 *                                                A rich text cannot: it is
 *                                                edited in Studio's panel
 *
 * What v2 adds to v1: selection by component key, editing text on the page
 * (plain text only: a paste arrives without the site's styles), an answer to
 * Studio's ping, so Studio can say when the site stopped answering, and Cmd+K or
 * Ctrl+K on the page, which opens Studio's search (US-R103). No other key press
 * is passed on, and never what was typed with it.
 *
 * The page is not drawn again while somebody types on it, since that would take
 * the cursor away. The newest update is kept and drawn when the text is left, so
 * a change made in Studio meanwhile, such as Undo, is on the page then.
 *
 * Security model (unchanged from v1): messages are accepted ONLY from
 * window.parent AND only when event.origin equals studioOrigin exactly;
 * messages are posted ONLY to studioOrigin, never '*'. The bridge does
 * nothing outside an iframe. Text typed on the page is sent to Studio as text
 * (innerText), never as HTML, and only text is written back into the page.
 */
(function (global) {
  'use strict'

  var VERSION = 2
  var FROM_STUDIO = 'resotone-studio'
  var FROM_BRIDGE = 'resotone-bridge'
  var ORIGIN_RE = /^https?:\/\/[^/?#\s]+$/
  var PATH_RE = /^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+){0,19}$/
  var KEY_RE = /^[A-Za-z0-9_-]{1,64}$/
  var PATH = 'data-resotone-path'
  var KEY = 'data-resotone-key'
  var NAME = 'data-resotone-component'
  var TEXT = 'data-resotone-text'
  var MAX_TEXT = 20000

  function inactive(reason) {
    return { active: false, reason: reason, destroy: function () {} }
  }

  function init(opts) {
    opts = opts || {}
    var studioOrigin = opts.studioOrigin
    if (typeof studioOrigin !== 'string' || !ORIGIN_RE.test(studioOrigin)) {
      return inactive('studioOrigin must be an exact origin like https://studio.example')
    }
    if (global.parent === global) {
      return inactive('not inside an iframe')
    }
    var doc = global.document

    function post(type, payload) {
      var msg = { source: FROM_BRIDGE, v: VERSION, type: type }
      for (var k in payload) {
        if (Object.prototype.hasOwnProperty.call(payload, k)) msg[k] = payload[k]
      }
      global.parent.postMessage(msg, studioOrigin)
    }

    // White on the default is readable (4.9:1), as the name on the label is.
    var accent = typeof opts.accent === 'string' && /^#[0-9a-fA-F]{3,8}$/.test(opts.accent) ? opts.accent : '#c8412d'

    // Two fixed overlays that never intercept pointers: a faint frame on hover,
    // a solid one with the component's name on the selection.
    function overlay(css, labelCss) {
      var box = doc.createElement('div')
      box.setAttribute('data-resotone-overlay', '')
      box.style.cssText =
        'position:fixed;z-index:2147483646;pointer-events:none;display:none;box-sizing:border-box;' + css
      var label = doc.createElement('span')
      label.style.cssText =
        'position:absolute;white-space:nowrap;font:500 11px/18px system-ui,sans-serif;padding:0 7px;' +
        'border-radius:5px;color:#fff;background:' + accent + ';' + labelCss
      box.appendChild(label)
      doc.body.appendChild(box)
      // The key is tracked, not the element: the site re-renders on every
      // update and replaces the element, so the frame is found again by key.
      return { box: box, label: label, el: null, key: null }
    }
    var hover = overlay('border:1px solid ' + accent + ';border-radius:4px;opacity:.5', 'display:none')
    var selected = overlay(
      'outline:2px solid ' + accent + ';outline-offset:2px;border-radius:6px;z-index:2147483647',
      'left:0;top:-20px',
    )

    function byKey(key) {
      return key && KEY_RE.test(key) ? doc.querySelector('[' + KEY + '="' + key + '"]') : null
    }

    function nameOf(el) {
      var n = el && el.getAttribute(NAME)
      return n && n.length <= 64 ? n : el ? el.getAttribute(KEY) : ''
    }

    function place(o, el) {
      o.el = el
      if (!el) {
        o.box.style.display = 'none'
        return
      }
      var r = el.getBoundingClientRect()
      o.box.style.display = 'block'
      o.box.style.left = r.left + 'px'
      o.box.style.top = r.top + 'px'
      o.box.style.width = r.width + 'px'
      o.box.style.height = r.height + 'px'
      o.label.textContent = nameOf(el)
    }

    function component(node) {
      var el = node && node.nodeType === 1 ? node : node && node.parentElement
      el = el && el.closest ? el.closest('[' + KEY + ']') : null
      return el && KEY_RE.test(el.getAttribute(KEY)) ? el : null
    }

    function valuePath(node) {
      var el = node && node.nodeType === 1 ? node : node && node.parentElement
      el = el && el.closest ? el.closest('[' + PATH + ']') : null
      var p = el && el.getAttribute(PATH)
      return p && PATH_RE.test(p) ? p : null
    }

    function setSelected(key) {
      selected.key = key && KEY_RE.test(key) ? key : null
      place(selected, byKey(selected.key))
    }

    function onMove(e) {
      var el = component(e.target)
      if (el !== hover.el) {
        hover.key = el ? el.getAttribute(KEY) : null
        place(hover, el && el !== selected.el ? el : null)
      }
    }

    // The mouse left the page, so no move says what it is over.
    function onOut(e) {
      if (e.relatedTarget) return
      hover.key = null
      place(hover, null)
    }

    function onReflow() {
      if (selected.key) place(selected, byKey(selected.key))
      if (hover.key) {
        var h = byKey(hover.key)
        place(hover, h && h !== selected.el ? h : null)
      }
    }

    // ---- Updates from Studio ----
    // The newest one, and whether the page still has to draw it.
    var latest = null
    var behind = false
    var pressed = false
    // The text that is being left, and the one Studio took the focus from.
    var left = null
    var back = null
    // The texts typed in since the page was loaded.
    var typedIn = []

    // Drawing replaces the element with the cursor, or the one being clicked.
    function busy() {
      return pressed || (inline && doc.hasFocus() && isText(doc.activeElement))
    }

    function settle() {
      if (behind && !busy()) draw()
    }

    function draw() {
      behind = false
      if (typeof opts.onUpdate === 'function') opts.onUpdate(latest)
      global.requestAnimationFrame(function () {
        typedIn = typedIn.filter(showValue)
        onReflow()
        if (inline) setInline(true)
      })
    }

    // The value on a path of the newest update; undefined when there is none.
    function valueAt(path) {
      return path.split('.').reduce(function (node, seg) {
        return node == null ? undefined : node[seg]
      }, latest)
    }

    // A site that only draws what differs from its last drawing does not know
    // what was typed, so it leaves that on the page when Studio took it back.
    function showValue(el) {
      if (!doc.contains(el) || !isText(el)) return false
      var value = valueAt(el.getAttribute(PATH))
      value = value == null ? '' : String(value)
      if (textOf(el) !== value) el.textContent = value
      return true
    }

    function onPress(e) {
      pressed = e.button === 0
    }

    // On mouseup, or on the first move after one that the page did not get. The
    // click comes first.
    function onRelease(e) {
      if (!pressed || e.buttons & 1) return
      pressed = false
      global.setTimeout(settle, 0)
    }

    // The cursor is not in the next element until the event is over.
    function onLeave(e) {
      left = isText(e.target) ? e.target.getAttribute(PATH) : null
      global.setTimeout(function () {
        left = null
        settle()
      }, 0)
    }

    // The window loses the focus right after the text did.
    function onBlur() {
      back = left
    }

    // Studio gave the focus back, as when its search is closed. A click puts the
    // cursor where it hits.
    function onFocus() {
      var el = inline && back && !pressed && doc.activeElement === doc.body && doc.querySelector('[' + TEXT + '][' + PATH + '="' + back + '"]')
      back = null
      if (!el) return
      el.focus({ preventScroll: true })
      var sel = global.getSelection()
      sel.selectAllChildren(el)
      sel.collapseToEnd()
    }

    // ---- Text on the page (US-R114) ----
    var inline = false
    var textEls = []

    // An element with a text that can be typed in. A rich text is a list.
    function isText(el) {
      var path = el && el.hasAttribute && el.hasAttribute(TEXT) && el.getAttribute(PATH)
      return !!path && PATH_RE.test(path) && Object(valueAt(path)) !== valueAt(path)
    }

    function setInline(on) {
      inline = !!on
      textEls.forEach(function (el) {
        el.removeAttribute('contenteditable')
        el.style.outline = ''
        el.style.cursor = ''
      })
      textEls = []
      if (!inline) return
      var list = doc.querySelectorAll('[' + TEXT + '][' + PATH + ']')
      for (var i = 0; i < list.length; i++) {
        if (!isText(list[i])) continue
        list[i].setAttribute('contenteditable', 'plaintext-only')
        list[i].style.outline = '1px dashed ' + accent
        list[i].style.cursor = 'text'
        textEls.push(list[i])
      }
    }

    // The text as it was typed: innerText is what is on screen, so capitals that
    // are only a style are turned off while it is read. The browser keeps a line
    // break at the end of an emptied text and after a last empty line.
    function textOf(el) {
      var style = el.style.textTransform
      el.style.textTransform = 'none'
      var s = String(el.innerText == null ? el.textContent : el.innerText)
      el.style.textTransform = style
      return s.replace(/\n$/, '')
    }

    function onInput(e) {
      var el = e.target
      if (!inline || !isText(el)) return
      if (typedIn.indexOf(el) < 0) typedIn.push(el)
      var value = textOf(el)
      // An update that is kept is from before this text, and Studio answers a text
      // with a new one. A text longer than Studio takes is not sent, so then the
      // page goes back to the draft when it is left.
      behind = value.length > MAX_TEXT
      if (!behind) post('text', { path: el.getAttribute(PATH), value: value })
    }

    // A paste is plain text, never the source's markup or styles.
    function onPaste(e) {
      var el = e.target && e.target.closest ? e.target.closest('[' + TEXT + ']') : null
      if (!inline || !isText(el)) return
      e.preventDefault()
      var text = (e.clipboardData && e.clipboardData.getData('text/plain')) || ''
      var sel = global.getSelection && global.getSelection()
      if (!sel || !sel.rangeCount) return
      var range = sel.getRangeAt(0)
      range.deleteContents()
      range.insertNode(doc.createTextNode(text))
      range.collapse(false)
      onInput({ target: el })
    }

    // Capture phase: a click selects the component; it must not follow a link
    // or submit a form inside the preview. While typing on the page a click in
    // a text element places the caret instead, also when the text is in a link, a
    // button or a <summary>.
    function onClick(e) {
      var el = component(e.target)
      if (inline) {
        var t = e.target && e.target.closest ? e.target.closest('[' + TEXT + ']') : null
        if (isText(t)) {
          if (el) {
            setSelected(el.getAttribute(KEY))
            post('select', { key: el.getAttribute(KEY), path: valuePath(e.target) })
          }
          e.preventDefault()
          e.stopPropagation()
          return
        }
        // A space or Enter typed in such a text: the browser makes a click of it
        // on the element around the text.
        if (e.detail === 0 && isText(doc.activeElement) && e.target.contains(doc.activeElement)) {
          e.preventDefault()
          e.stopPropagation()
          return
        }
      }
      if (!el && !valuePath(e.target)) return
      e.preventDefault()
      e.stopPropagation()
      if (el) setSelected(el.getAttribute(KEY))
      place(hover, null)
      post('select', { key: el ? el.getAttribute(KEY) : null, path: valuePath(e.target) })
    }

    // The one shortcut that must also work with the cursor on the page.
    function onKey(e) {
      if (!(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey || String(e.key).toLowerCase() !== 'k') return
      e.preventDefault()
      post('palette')
    }

    function onMessage(e) {
      if (e.source !== global.parent || e.origin !== studioOrigin) return
      var d = e.data
      if (!d || d.source !== FROM_STUDIO || d.v !== VERSION) return
      if (d.type === 'update' && d.envelope) {
        latest = d.envelope
        behind = true
        settle()
      } else if (d.type === 'select') {
        setSelected(typeof d.key === 'string' ? d.key : null)
        if (selected.el && selected.el.scrollIntoView) {
          selected.el.scrollIntoView({ block: 'center', behavior: 'smooth' })
        }
      } else if (d.type === 'inline') {
        setInline(d.enabled === true)
      } else if (d.type === 'ping' && typeof d.id === 'number') {
        post('pong', { id: d.id })
      }
    }

    global.addEventListener('message', onMessage)
    doc.addEventListener('mousemove', onMove, true)
    doc.addEventListener('mousemove', onRelease, true)
    doc.addEventListener('mouseout', onOut, true)
    doc.addEventListener('mousedown', onPress, true)
    doc.addEventListener('mouseup', onRelease, true)
    doc.addEventListener('focusout', onLeave, true)
    global.addEventListener('blur', onBlur)
    global.addEventListener('focus', onFocus)
    doc.addEventListener('click', onClick, true)
    doc.addEventListener('input', onInput, true)
    doc.addEventListener('paste', onPaste, true)
    doc.addEventListener('keydown', onKey, true)
    global.addEventListener('scroll', onReflow, true)
    global.addEventListener('resize', onReflow)
    post('ready', { href: String(global.location.href), capabilities: ['select', 'inline', 'ping', 'palette'] })

    return {
      active: true,
      destroy: function () {
        setInline(false)
        global.removeEventListener('message', onMessage)
        doc.removeEventListener('mousemove', onMove, true)
        doc.removeEventListener('mousemove', onRelease, true)
        doc.removeEventListener('mouseout', onOut, true)
        doc.removeEventListener('mousedown', onPress, true)
        doc.removeEventListener('mouseup', onRelease, true)
        doc.removeEventListener('focusout', onLeave, true)
        global.removeEventListener('blur', onBlur)
        global.removeEventListener('focus', onFocus)
        doc.removeEventListener('click', onClick, true)
        doc.removeEventListener('input', onInput, true)
        doc.removeEventListener('paste', onPaste, true)
        doc.removeEventListener('keydown', onKey, true)
        global.removeEventListener('scroll', onReflow, true)
        global.removeEventListener('resize', onReflow)
        ;[hover.box, selected.box].forEach(function (b) {
          if (b.parentNode) b.parentNode.removeChild(b)
        })
      },
    }
  }

  // attrs({ key, component, path, text }) -> the attributes to spread on an
  // element, so a site does not have to spell them.
  function attrs(o) {
    var out = {}
    if (o && o.key) out[KEY] = o.key
    if (o && o.component) out[NAME] = o.component
    if (o && o.path) out[PATH] = o.path
    if (o && o.text) out[TEXT] = ''
    return out
  }

  global.ResotoneBridge = { version: VERSION, init: init, attrs: attrs }
})(window)
