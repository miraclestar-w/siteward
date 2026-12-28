import type { GovernanceTrendPoint, WorkplaceRiskSummary } from '../../api/types'

// The denominator is the visible set of workplaces, not the unfiltered national total.
export function workplaceMetrics(sites: WorkplaceRiskSummary[]) {
  const total = sites.length
  const covered = sites.filter((s) => s.last_inspected_date && s.days_since_inspect <= 90).length
  const dual = sites.filter((s) => s.has_dual_circuits).length
  const coverage = total ? (covered * 100) / total : null
  return {
    total, covered, dual, coverage,
    dualPct: total ? (dual * 100) / total : null,
    highRisk: sites.filter((s) => s.risk_tier === 'critical' || s.risk_tier === 'high').length,
    incidents: sites.reduce((sum, s) => sum + s.incidents_90d, 0),
    open: sites.reduce((sum, s) => sum + s.open_rectifications, 0),
    overdue: sites.reduce((sum, s) => sum + s.overdue_count, 0),
  }
}

// Snapshots saved before sample counts existed can contain estimates. Do not
// treat these as measured values or invent points between valid observations.
export function measuredTrend(trend?: GovernanceTrendPoint[] | null) {
  return (trend ?? []).map((pt) =>
    pt.sample_count && pt.sample_count > 0 && Number.isFinite(pt.compliance_pct)
      ? pt
      : { ...pt, compliance_pct: null },
  )
}
