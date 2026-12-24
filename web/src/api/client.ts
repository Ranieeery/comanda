import createClient from 'openapi-fetch'

import { setOffline } from '../offline/connection'
import type { components, paths } from './schema'

export type Account = components['schemas']['Account']
export type Card = components['schemas']['Card']
export type Category = components['schemas']['Category']
export type Cycle = components['schemas']['Cycle']
export type CyclePlan = components['schemas']['CyclePlan']
export type Fixed = components['schemas']['Fixed']
export type FixedInput = components['schemas']['FixedInput']
export type Forecast = components['schemas']['Forecast']
export type Goal = components['schemas']['Goal']
export type GoalInput = components['schemas']['GoalInput']
export type Goals = components['schemas']['Goals']
export type Import = components['schemas']['Import']
export type Kind = components['schemas']['Kind']
export type NewImport = components['schemas']['NewImport']
export type NewPlan = components['schemas']['NewPlan']
export type NewTransaction = components['schemas']['NewTransaction']
export type Owed = components['schemas']['Owed']
export type OwedTab = components['schemas']['OwedTab']
export type Outflow = components['schemas']['Outflow']
export type PastCycle = components['schemas']['PastCycle']
export type Person = components['schemas']['Person']
export type Plan = components['schemas']['Plan']
export type Problem = components['schemas']['Problem']
export type Review = components['schemas']['Review']
export type ReviewItem = components['schemas']['ReviewItem']
export type Share = components['schemas']['Share']
export type Transaction = components['schemas']['Transaction']
export type User = components['schemas']['User']

/** Typed calls to the service, from the same origin. `npm run api` updates the types. */
export const api = createClient<paths>({
  // The first access after a while wakes up the service and the database, which takes seconds.
  fetch: (request) => fetch(request, { signal: AbortSignal.timeout(20_000) }),
})

/** An answer other than success. `status` 0 means that the service did not answer. */
export class ApiError extends Error {
  constructor(readonly status: number, readonly fields: Record<string, string> = {}) {
    super(`the service answered ${status}`)
  }
}

/** Gives the data of a call, or throws an ApiError. */
export async function send<T>(call: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  let result
  try {
    result = await call
  } catch {
    setOffline(true)
    throw new ApiError(0)
  }
  setOffline(false)
  const { data, error, response } = result
  if (!response.ok) throw new ApiError(response.status, (error as Problem | undefined)?.fields)
  return data as T
}
