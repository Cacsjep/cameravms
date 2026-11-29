// One tooltip for the whole app, in the app's own style. It replaces the browser's `title` bubbles.
//
// It shows for:
//   - any element with data-tip="text"
//   - icon-only buttons and links, using their aria-label
//   - any element with data-cut, using its own text, but only while that text is cut off with an ellipsis

const DELAY = 450
const tip = document.createElement('div')
tip.className = 'tip'
tip.setAttribute('aria-hidden', 'true') // the same words are already available to screen readers
document.body.appendChild(tip)

let timer = 0
let current: Element | null = null

function textFor(el: Element): string {
  if (el.hasAttribute('data-cut')) {
    const h = el as HTMLElement
    return h.scrollWidth > h.clientWidth + 1 ? (h.textContent ?? '').trim() : ''
  }
  return el.getAttribute('data-tip') ?? el.getAttribute('aria-label') ?? ''
}

function find(target: EventTarget | null): Element | null {
  return target instanceof Element ? target.closest('[data-tip], [data-cut], button[aria-label], a[aria-label]') : null
}

function place(el: Element) {
  const r = el.getBoundingClientRect()
  const t = tip.getBoundingClientRect()
  const gap = 8
  // Below the element by default; above it when there is no room underneath.
  const below = r.bottom + gap + t.height <= window.innerHeight - 8
  const top = below ? r.bottom + gap : r.top - gap - t.height
  const left = Math.min(window.innerWidth - t.width - 8, Math.max(8, r.left + r.width / 2 - t.width / 2))
  tip.style.top = Math.round(top) + 'px'
  tip.style.left = Math.round(left) + 'px'
}

function show(el: Element, delay: number) {
  if (el === current) return
  hide()
  current = el
  timer = window.setTimeout(() => {
    if (!el.isConnected) return
    const text = textFor(el)
    if (!text) return
    tip.textContent = text
    place(el)
    tip.classList.add('on')
  }, delay)
}

function hide() {
  clearTimeout(timer)
  current = null
  tip.classList.remove('on')
}

document.addEventListener('pointerover', (e) => {
  if (e.pointerType !== 'mouse') return
  const el = find(e.target)
  if (el) show(el, DELAY)
  else hide()
})
document.addEventListener('pointerout', (e) => {
  if (current && !find(e.relatedTarget)) hide()
})
// Keyboard users get the same tooltip when an element receives visible focus.
document.addEventListener('focusin', (e) => {
  const el = find(e.target)
  if (el && (e.target as Element).matches(':focus-visible')) show(el, 150)
})
document.addEventListener('focusout', hide)
document.addEventListener('pointerdown', hide)
document.addEventListener('keydown', (e) => e.key === 'Escape' && hide())
window.addEventListener('scroll', hide, true)
window.addEventListener('blur', hide)
