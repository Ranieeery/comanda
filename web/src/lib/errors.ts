import { ApiError } from '../api/client'

/** What to tell the person. `known` has the text of each refused field, or of each status. */
export function explain(error: Error, known: Record<string, string> = {}) {
  if (!(error instanceof ApiError)) return 'Algo deu errado. Tente de novo.'
  if (error.status === 0) return 'Sem conexão com o servidor. Nada foi perdido, tente de novo.'
  if (error.status >= 500) return 'O servidor teve um problema. Tente de novo.'
  const refused = Object.keys(error.fields).map((field) => known[field]).find(Boolean)
  return refused ?? known[error.status] ?? 'O servidor não aceitou. Tente de novo.'
}
