export function byID<T extends HTMLElement = HTMLElement>(id: string): T {
  const node = document.getElementById(id)
  if (!node) throw new Error('Falta el elemento de interfaz «' + id + '».')
  return node as T
}

export function el<K extends keyof HTMLElementTagNameMap>(tag: K, className = '', content = '') {
  const node = document.createElement(tag)
  node.className = className
  node.textContent = content
  return node
}

export function button(text: string, action: () => void, className = 'text-action') {
  const control = el('button', className, text)
  control.type = 'button'
  control.addEventListener('click', action)
  return control
}

// Keep the current episode visible without scrolling the player or the document.
export function revealListItem(list: HTMLElement, item: HTMLElement) {
  if (!list.clientHeight || list.scrollHeight <= list.clientHeight) return
  const viewportTop = list.getBoundingClientRect().top + list.clientTop
  const style = getComputedStyle(list)
  const top = viewportTop + (Number.parseFloat(style.scrollPaddingTop) || 0)
  const bottom = viewportTop + list.clientHeight - (Number.parseFloat(style.scrollPaddingBottom) || 0)
  const row = item.getBoundingClientRect()
  if (row.top < top || row.height > bottom - top) list.scrollTop += row.top - top
  else if (row.bottom > bottom) list.scrollTop += row.bottom - bottom
}

export function creditLink(text: string, address: string) {
  if (!address.startsWith('https://')) return document.createTextNode(text)
  const link = el('a', '', text)
  link.href = address
  link.target = '_blank'
  link.rel = 'noopener noreferrer'
  return link
}

