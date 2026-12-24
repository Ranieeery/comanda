import type { Goal } from '../api/client'
import { percent } from '../lib/goals'
import type { ReactNode } from 'react'
import { Tile } from './icons'

/** Each goal, and how far it is. */
export const GoalRows = ({ goals, details }: { goals: Goal[]; details?: (goal: Goal) => ReactNode }) => (
  <ul className="rows">
    {goals.map((g) => (
      <li key={g.id}>
        <a className="row" href={`#meta/${g.id}`}>
          <Tile category={g.icon} />
          <span>
            <span className="pair"><b>{g.name}</b><b>{percent(g)}%</b></span>
            <span className="pair"><span className="bar"><i style={{ width: `${percent(g)}%` }} /></span></span>
            {details?.(g)}
          </span>
        </a>
      </li>
    ))}
  </ul>
)
