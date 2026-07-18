// Compare selection state, shared between the shots list (checkboxes)
// and the compare view. Kept in context + sessionStorage so navigating
// back and forth doesn't lose the basket.
import { createContext, useContext, useState, type ReactNode } from 'react'

interface CompareCtx {
  ids: number[]
  toggle: (id: number) => void
  clear: () => void
}

const Ctx = createContext<CompareCtx>({ ids: [], toggle: () => {}, clear: () => {} })

const KEY = 'compare-ids'
// Matches the 8-slot validated palette so every shot keeps a unique color.
const MAX_COMPARE = 8

function loadIds(): number[] {
  try {
    return JSON.parse(sessionStorage.getItem(KEY) ?? '[]')
  } catch {
    return []
  }
}

export function CompareProvider({ children }: { children: ReactNode }) {
  const [ids, setIds] = useState<number[]>(loadIds)

  const persist = (next: number[]) => {
    setIds(next)
    sessionStorage.setItem(KEY, JSON.stringify(next))
  }

  const toggle = (id: number) => {
    const next = ids.includes(id)
      ? ids.filter((x) => x !== id)
      : ids.length >= MAX_COMPARE
        ? ids
        : [...ids, id]
    persist(next)
  }

  return <Ctx.Provider value={{ ids, toggle, clear: () => persist([]) }}>{children}</Ctx.Provider>
}

export const useCompare = () => useContext(Ctx)
export { MAX_COMPARE }
