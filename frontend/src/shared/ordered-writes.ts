import { within } from './async'

/**
 * Keeps the changes to one store in the order they were requested and lets
 * reads wait for them, so a view never shows data older than a change already
 * made. A change keeps its place while it prepares its request.
 */
export function orderedWrites(readWait: number) {
  let pending: Promise<unknown> = Promise.resolve()
  return {
    /** Runs the change once every change requested before it has finished, failed or not. */
    write<T>(change: () => Promise<T>): Promise<T> {
      const next = pending.then(change)
      pending = next.catch(() => {})
      return next
    },
    /** Resolves when the changes requested so far have finished, or after readWait milliseconds. */
    settled: async () => {
      await within(pending, readWait)
    },
  }
}
