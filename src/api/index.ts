import type { Api } from './types'
import { fakeApi } from './fake'
import { realApi } from './real'

// Fake data is used by the plain dev server; a built app, or a dev server with VITE_BACKEND set, talks to the backend.
export const fake = import.meta.env.VITE_FAKE === '1' || (import.meta.env.DEV && !import.meta.env.VITE_BACKEND)

// The UI talks to this object only.
export const api: Api = fake ? fakeApi : realApi
export { streamUrl } from './real'
export * from './types'
