import type { SeriesSnapshot } from './api'

interface IndexIdentity {
  publisherId?: string
  slug?: string
}

/**
 * Builds the library snapshot of an open anime. The episode index reports the
 * publisher's series and slug; the catalog entry supplies its title and cover.
 */
export function seriesContext(animeID: string, anime: Promise<{ title: string; cover: string }>) {
  const slugs = new Map<string, string>()
  return {
    learn({ publisherId, slug }: IndexIdentity) {
      if (publisherId && (slug || !slugs.has(publisherId))) slugs.set(publisherId, slug ?? '')
    },
    async snapshot(series: string): Promise<SeriesSnapshot> {
      const { title, cover } = await anime
      // The library keeps only secure covers; a missing one still saves the series.
      const secure = cover?.startsWith('https://') ? cover : ''
      return { series, anime: animeID, slug: slugs.get(series) ?? '', title, cover: secure }
    },
  }
}

export type SeriesContext = ReturnType<typeof seriesContext>
