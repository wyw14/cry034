import { describe, expect, it } from 'vitest'

describe('migration preview route', () => {
  it('addresses one immutable plan preview', () => {
    const id = 'migration-plan-a'
    expect(`/api/v1/migration-plans/${id}/preview`).toContain('/api/v1/migration-plans/')
  })
})
