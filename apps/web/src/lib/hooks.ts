import { useEffect, useState } from 'react'

/** Current time, refreshed on an interval while `active`. */
export function useNow(active = true, interval = 100) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!active) return
    const id = window.setInterval(() => setNow(Date.now()), interval)
    return () => window.clearInterval(id)
  }, [active, interval])
  return now
}

/** Whether a media query matches, kept up to date as the window changes. */
export function useMedia(query: string) {
  const [matches, setMatches] = useState(() => typeof window !== 'undefined' && window.matchMedia(query).matches)
  useEffect(() => {
    const mq = window.matchMedia(query)
    const update = () => setMatches(mq.matches)
    update()
    mq.addEventListener('change', update)
    return () => mq.removeEventListener('change', update)
  }, [query])
  return matches
}

export type Tier = 'phone' | 'tablet' | 'desktop'

/**
 * Which kind of screen the game is on, by width: a phone, a tablet (768px and up), or a
 * laptop or desktop (1024px and up). The layouts change in CSS; this is for the few things
 * that are numbers rather than classes, such as how big an avatar is drawn.
 */
export function useTier(): Tier {
  const tablet = useMedia('(min-width: 768px)')
  const desktop = useMedia('(min-width: 1024px)')
  return desktop ? 'desktop' : tablet ? 'tablet' : 'phone'
}

/** A size for each kind of screen: the phone's, and optionally bigger ones. */
export function useSized(phone: number, tablet = phone, desktop = tablet) {
  const tier = useTier()
  return tier === 'desktop' ? desktop : tier === 'tablet' ? tablet : phone
}
