import createClient from 'openapi-fetch'

import type { components, paths } from './schema'

export type Account = components['schemas']['Account']
export type Category = components['schemas']['Category']
export type Problem = components['schemas']['Problem']
export type Transaction = components['schemas']['Transaction']
export type User = components['schemas']['User']

/** Typed calls to the service, from the same origin. `npm run api` updates the types. */
export const api = createClient<paths>()
