import '../../styles/page.css'
import { button, el } from './dom'
import { t } from './i18n'

export interface LoadMessages {
  loading: string
  /** Shown when the failure carries no message of its own. */
  failed: string
}

/** The heading and body of a section page such as Inicio, Mi lista or Horario. */
export function createView(root: HTMLElement, title: string, id: string, subtitle = '') {
  const header = el('header', 'page-heading')
  const headings = el('div')
  const heading = el('h1', '', title)
  heading.id = id
  heading.tabIndex = -1
  const caption = el('p', 'page-subtitle', subtitle)
  caption.hidden = !subtitle
  headings.append(heading, caption)
  header.append(headings)
  const body = el('div', 'page-body')
  root.replaceChildren(header, body)
  return { header, caption, body }
}

/** A link to another section, shaped like a button with an arrow. */
export function shortcutLink(label: string, hash: string) {
  const link = el('a', 'page-shortcut', label)
  link.href = hash
  link.dataset.nav = ''
  const arrow = el('span', '', '→')
  arrow.setAttribute('aria-hidden', 'true')
  link.append(arrow)
  return link
}

/**
 * Fills the body with what read() returns. A failure keeps its reason on screen
 * with a way to retry. A placeholder keeps the room of the result while it
 * loads, so what follows does not move; the loading message is then only read out.
 */
export async function loadView<T>(body: HTMLElement, signal: AbortSignal, messages: LoadMessages,
  read: () => Promise<T>, render: (result: T) => void, placeholder?: () => HTMLElement) {
  const status = el('output', 'view-status page-status', messages.loading)
  status.classList.toggle('visually-hidden', placeholder !== undefined)
  body.replaceChildren(status, ...placeholder ? [placeholder()] : [])
  try {
    const result = await read()
    if (!signal.aborted) render(result)
  } catch (error) {
    if (signal.aborted) return
    status.textContent = error instanceof Error ? error.message : messages.failed
    status.classList.remove('visually-hidden')
    const retry = () => void loadView(body, signal, messages, read, render, placeholder)
    body.replaceChildren(status, button(t('Reintentar', 'Torna-ho a provar'), retry, 'schedule-option page-retry'))
  }
}
