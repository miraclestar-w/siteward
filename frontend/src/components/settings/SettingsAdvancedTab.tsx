import { useState, type ReactNode } from 'react'
import { ChevronDown, DatabaseBackup, KeyRound, ShieldCheck, Stethoscope } from 'lucide-react'
import { ApiTokensPanel } from './ApiTokensPanel'
import { EnterpriseGovernancePanel } from './EnterpriseGovernancePanel'
import { SettingsAuditBackupTab } from './SettingsAuditBackupTab'
import { SystemDiagnosticsPanel } from './SystemDiagnosticsPanel'
import { StatusBadge } from '../ui/StatusBadge'

interface Props {
  isAdmin: boolean
  telemetryEnabled: boolean
  simulatorEnabled: boolean
  onNotify: (msg: string, isErr?: boolean) => void
}

type SectionKey = 'api_tokens' | 'enterprise' | 'diagnostics' | 'backup_audit'

interface AccordionSectionProps {
  id: SectionKey
  title: string
  subtitle: string
  icon: ReactNode
  badge?: string
  open: boolean
  onToggle: (id: SectionKey) => void
  children: ReactNode
}

function AccordionSection({ id, title, subtitle, icon, badge, open, onToggle, children }: AccordionSectionProps) {
  return (
    <section className="dcim-card overflow-hidden">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={`advanced-section-${id}`}
        onClick={() => onToggle(id)}
        className="w-full px-4 py-3.5 sm:px-5 sm:py-4 flex items-center justify-between gap-3 text-left cursor-pointer hover:bg-white/[0.02] transition"
      >
        <div className="flex items-start gap-3 min-w-0">
          <span
            className="mt-0.5 p-1.5 border shrink-0"
            style={{ background: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--text-2)' }}
          >
            {icon}
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold">{title}</h2>
              {badge && (
                <span
                  className="px-1.5 py-0.5 text-[10px] font-mono border"
                  style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}
                >
                  {badge}
                </span>
              )}
            </div>
            <p className="text-[11px] mt-0.5 leading-relaxed" style={{ color: 'var(--text-3)' }}>
              {subtitle}
            </p>
          </div>
        </div>
        <ChevronDown
          size={15}
          className={`shrink-0 transition-transform ${open ? 'rotate-180' : ''}`}
          style={{ color: 'var(--text-3)' }}
        />
      </button>

      {open && (
        <div
          id={`advanced-section-${id}`}
          className="px-4 pb-5 pt-4 sm:px-5 border-t space-y-5"
          style={{ borderColor: 'var(--border)' }}
        >
          {children}
        </div>
      )}
    </section>
  )
}

export function SettingsAdvancedTab({ isAdmin, telemetryEnabled, simulatorEnabled, onNotify }: Props) {
  const [openSections, setOpenSections] = useState<Record<SectionKey, boolean>>({
    api_tokens: false,
    enterprise: false,
    diagnostics: false,
    backup_audit: false,
  })

  const toggle = (key: SectionKey) => {
    setOpenSections((prev) => ({ ...prev, [key]: !prev[key] }))
  }

  return (
    <div className="space-y-4 text-xs">
      <div className="dcim-card px-4 py-3.5 sm:px-5 flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold">高级运维与系统集成</div>
          <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-3)' }}>
            所有低频企业运维与外部集成能力均已按模块折叠收纳，按需展开即可使用，不影响日常职场治理与机房 DCIM 操作。
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge
            status={telemetryEnabled ? 'online' : 'offline'}
            label={telemetryEnabled ? '实时采集已启用' : '纯治理模式'}
          />
          {simulatorEnabled && <StatusBadge status="warning" label="仿真演练已启用" />}
        </div>
      </div>

      <AccordionSection
        id="api_tokens"
        title="开放 API（OpenAPI 3.1）与 Scoped API 令牌"
        subtitle="下载 OpenAPI 3.1 规范，或为 CMDB / ITSM / Ansible / 外部脚本签发按机房隔离的受限访问令牌（PAT）"
        icon={<KeyRound size={14} />}
        badge="REST / PAT"
        open={openSections.api_tokens}
        onToggle={toggle}
      >
        <div className="dcim-subcard p-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-xs font-semibold">开放 API 规范与外部系统集成（OpenAPI 3.1）</h3>
            <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
              支持 CMDB、ITSM、Ansible、Terraform 与外部监控系统通过标准 REST / Webhook 对接
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <a href="/api/v1/openapi.json" target="_blank" rel="noreferrer" className="sw-btn-ghost py-1.5 px-3">
              查看 OpenAPI 3.1 JSON
            </a>
            <a href="/api/v1/openapi.json" download="siteward-openapi-3.1.json" className="sw-btn-ghost py-1.5 px-3">
              下载 API 规范
            </a>
          </div>
        </div>
        <ApiTokensPanel isAdmin={isAdmin} />
      </AccordionSection>

      <AccordionSection
        id="enterprise"
        title="通知投递审计 · 企业 SSO · 加密灾备与恢复演练"
        subtitle="查看钉钉/企微/飞书推送记录并一键重试，配置 OIDC/企微/飞书单点登录，执行定时加密 S3 归档与 SHA-256 恢复演练"
        icon={<ShieldCheck size={14} />}
        badge="Webhook / SSO / S3"
        open={openSections.enterprise}
        onToggle={toggle}
      >
        <EnterpriseGovernancePanel isAdmin={isAdmin} onNotify={onNotify} />
      </AccordionSection>

      {isAdmin && (
        <AccordionSection
          id="diagnostics"
          title="系统运行诊断、安全基线与孤儿附件回收"
          subtitle="检查 PostgreSQL 连接池、Go 运行时内存、安全配置项体检，并按安全留存期清理未引用附件"
          icon={<Stethoscope size={14} />}
          badge="Admin"
          open={openSections.diagnostics}
          onToggle={toggle}
        >
          <SystemDiagnosticsPanel />
        </AccordionSection>
      )}

      <AccordionSection
        id="backup_audit"
        title="全量备份还原、Excel 导出与变更审计日志"
        subtitle="手工导出全量 Excel / ZIP / JSON 灾备包或增量导入还原，并按操作人与动作检索导出审计日志 CSV"
        icon={<DatabaseBackup size={14} />}
        badge="Backup / Audit"
        open={openSections.backup_audit}
        onToggle={toggle}
      >
        <SettingsAuditBackupTab
          isAdmin={isAdmin}
          telemetryEnabled={telemetryEnabled}
          simulatorEnabled={simulatorEnabled}
          hideIntegrationsAndDiagnostics
        />
      </AccordionSection>
    </div>
  )
}
