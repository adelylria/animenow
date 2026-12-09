export const Locale = { Spanish: 'es', Catalan: 'ca' } as const
export type Locale = typeof Locale[keyof typeof Locale]

const preferences = '/api/preferences'
let selected: Locale = Locale.Spanish
const numberFormats = {
  [Locale.Spanish]: new Intl.NumberFormat('es-ES', { useGrouping: true }),
  [Locale.Catalan]: new Intl.NumberFormat('ca-ES', { useGrouping: true }),
}

export function getLocale(): Locale {
  return selected
}

export function t(spanish: string, catalan: string): string {
  return selected === Locale.Catalan ? catalan : spanish
}

export function formatNumber(value: number): string {
  return numberFormats[selected].format(value)
}

function isLocale(value: unknown): value is Locale {
  return value === Locale.Spanish || value === Locale.Catalan
}

function staticTranslations() {
  const bindings = [
    { selector: 'data-ca', attribute: undefined },
    { selector: 'data-ca-label', attribute: 'aria-label' },
    { selector: 'data-ca-placeholder', attribute: 'placeholder' },
  ]
  return bindings.flatMap(({ selector, attribute }) =>
    [...document.querySelectorAll('[' + selector + ']')].map(element => {
      const es = (attribute ? element.getAttribute(attribute) : element.textContent) ?? ''
      const ca = element.getAttribute(selector) ?? ''
      return () => {
        const value = t(es, ca)
        if (attribute) element.setAttribute(attribute, value)
        else element.textContent = value
      }
    }))
}

export async function initializeLocale() {
  const translate = staticTranslations()
  const picker = document.querySelector<HTMLElement>('#locale-picker')!
  const buttons = [...picker.querySelectorAll<HTMLButtonElement>('button[data-locale]')]
  let saving = false

  function apply(locale: Locale) {
    selected = locale
    document.documentElement.lang = locale
    for (const update of translate) update()
    for (const button of buttons) button.setAttribute('aria-pressed', String(button.dataset.locale === locale))
  }

  const stored: { locale?: unknown } | undefined = await fetch(preferences, { signal: AbortSignal.timeout(2000) })
    .then(response => response.ok ? response.json() : undefined)
    .catch(() => undefined)
  apply(isLocale(stored?.locale) ? stored.locale : Locale.Spanish)

  return (refresh: () => void) => {
    for (const button of buttons) button.addEventListener('click', async () => {
      const locale = button.dataset.locale
      if (!isLocale(locale) || locale === selected || saving) return
      saving = true
      try {
        await fetch(preferences, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ locale }),
          signal: AbortSignal.timeout(2000),
        })
      } catch {
        // The interface can still switch for this session if settings are unavailable.
      } finally {
        apply(locale)
        refresh()
        saving = false
      }
    })
  }
}
