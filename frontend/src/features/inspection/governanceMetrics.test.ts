import { describe, expect, it } from 'vitest'
import type { GovernanceTrendPoint, WorkplaceRiskSummary } from '../../api/types'
import { measuredTrend, workplaceMetrics } from './governanceMetrics'

const site: WorkplaceRiskSummary = {
  location_id: 'a', name: 'A', code: 'A', city_name: 'A', risk_tier: 'high', risk_score: 70,
  open_rectifications: 2, overdue_count: 1, incidents_90d: 1, last_inspected_date: '2026-08-01',
  days_since_inspect: 90, has_dual_circuits: true, rack_count: 0, device_count: 0, schedule_recommendation: '',
}

const point: GovernanceTrendPoint = {
  date: '2026-08-01', avg_risk_score: 10, open_rectifications: 0, overdue_count: 0, inspections_completed: 1,
  incidents_count: 0, compliance_pct: 100,
}

describe('governance metrics', () => {
  it('uses only the visible workplaces and counts coverage independently of registered lines', () => {
    const other: WorkplaceRiskSummary = { ...site, location_id: 'b', risk_tier: 'low', days_since_inspect: 91 }
    const absent = { ...other, location_id: 'c', last_inspected_date: undefined, days_since_inspect: 0, has_dual_circuits: false }
    expect(workplaceMetrics([site, other, absent])).toMatchObject({ total: 3, covered: 1, dual: 2, highRisk: 1, incidents: 3, open: 6, overdue: 3 })
    expect(workplaceMetrics([other])).toMatchObject({ total: 1, coverage: 0, dualPct: 100, highRisk: 0, overdue: 1 })
    expect(workplaceMetrics([])).toMatchObject({ total: 0, coverage: null, dualPct: null })
  })

  it('keeps a measured zero and masks unverifiable or empty snapshots without mutating them', () => {
    const rows = [point, { ...point, sample_count: 0 }, { ...point, sample_count: 2, compliance_pct: 0 },
      { ...point, sample_count: 3, compliance_pct: null }, { ...point, sample_count: 1 }]
    expect(measuredTrend(rows).map(row => row.compliance_pct)).toEqual([null, null, 0, null, 100])
    expect(point.compliance_pct).toBe(100)
    expect(measuredTrend()).toEqual([])
    expect(measuredTrend(null)).toEqual([])
  })
})
