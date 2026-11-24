import { api } from '@/api/client'
import type { AdminCategory, RegionCount } from '@/api/types'
import { useResource, type Resource } from './hooks'

/** Every category, hidden ones included, in the order players see them. */
export function useCategories(): Resource<AdminCategory[]> {
  return useResource((signal) => api.categories(signal), [])
}

/** The regions some question is written for, with how many, for the region pickers. */
export function useRegionsInUse(): Resource<RegionCount[]> {
  return useResource((signal) => api.regions(signal), [])
}
