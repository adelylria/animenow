export const LoadState = { Queued: 'queued', Loading: 'loading', Ready: 'ready', Error: 'error' } as const
export type LoadState = typeof LoadState[keyof typeof LoadState]
