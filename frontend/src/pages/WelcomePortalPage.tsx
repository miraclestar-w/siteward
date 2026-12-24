import { useState } from 'react'
import type { GovernanceOverview } from '../api/types'
import { SiteWardLogo } from '../components/ui/SiteWardLogo'

interface Props {
  isAuthenticated: boolean
  overview?: GovernanceOverview
  onEnterConsole: (targetPage?: string) => void
}

const FAQ_ITEMS = [
  {
    q: '没有部署任何传感器或监控探针，可以先使用治理模块吗？',
    a: '可以。将 ENABLE_TELEMETRY 设为 false 后，系统仅依赖单库 PostgreSQL 运行，完整支持检查标准、台账管理、手机端飞检拍照、门禁离职核对、整改闭环与月报导出。',
  },
  {
    q: '外部供应商登录后，会看到其他供应商或别的职场的整改单吗？',
    a: '不会。供应商账号在数据库查询层与接口层绑定 vendor_id，列表与提交接口强制校验归属；属地负责人则按位置树范围（site_scopes）隔离，无法越权查看跨职场数据。',
  },
  {
    q: '分支职场交换机处于 NAT 内网后面，如何推送配置备份与指标？',
    a: '使用部署目录中的边缘模板：Telegraf 配合 vmagent 本地磁盘缓冲队列向中心 VictoriaMetrics 主动上报 64 位计数器；边缘 Oxidized 通过出向 POST 接口推送只读配置快照。',
  },
  {
    q: '专线 95 消峰带宽是如何计算的？',
    a: '同一时刻配对入向和出向速率并取较大值生成序列，按降序排列后剔除前 5% 的最高采样点，再对比签约带宽计算 95 峰值利用率。',
  },
  {
    q: '网络短时中断期间监控曲线会丢失吗？',
    a: '全量监控模式下，边缘 vmagent 将指标持久化写入本地磁盘缓冲队列（支持数小时断网续传）；ISP 拨测则在正常分钟仅保留汇总，异常分钟保留秒级原始采样。',
  },
  {
    q: '双节点高可用部署下如何避免脑裂，故障切换需要多久？',
    a: '主控节点使用 PostgreSQL 租约表（6 秒 TTL、2 秒续约）并设置 1 秒本地安全截止时间；续租异常立即主动退位，对端节点通过互检探针在 10 秒内接管调度与告警推送。',
  },
]

export function WelcomePortalPage({ isAuthenticated, overview, onEnterConsole }: Props) {
  const [mobileMenu, setMobileMenu] = useState(false)
  const [openFaq, setOpenFaq] = useState<Record<number, boolean>>({ 0: true })

  const roomsCount = overview?.total_workplaces ?? 4
  const highRiskCount = overview?.high_risk_workplaces ?? 2
  const coveragePct = overview?.rolling_coverage_pct ?? 75.0
  const pendingVerify = overview?.pending_verify_count ?? 1

  const toggleFaq = (idx: number) => {
    setOpenFaq((prev) => ({ ...prev, [idx]: !prev[idx] }))
  }

  return (
    <div className="min-h-screen w-full max-w-full overflow-x-hidden" style={{ background: '#0a0a0c', color: '#faf8f9' }}>
      {/* 1. Header */}
      <header className="sticky top-0 z-40 border-b backdrop-blur-md w-full" style={{ background: 'rgba(10,10,12,0.92)', borderColor: '#222325' }}>
        <div className="max-w-[1424px] mx-auto px-4 sm:px-6 h-16 sm:h-[76px] flex items-center justify-between gap-4">
          <a href="#top" className="inline-flex items-center gap-3 text-[17px] font-medium tracking-tight">
            <SiteWardLogo size={24} />
            <span>SiteWard</span>
          </a>

          <nav className="hidden lg:flex items-center gap-8 text-sm" style={{ color: '#e5e5e4' }}>
            <a href="#panels" className="hover:text-white transition">
              核心面板
            </a>
            <a href="#workflow" className="hover:text-white transition">
              治理流程
            </a>
            <a href="#modes" className="hover:text-white transition">
              运行模式
            </a>
            <a href="#faq" className="hover:text-white transition">
              运维问答
            </a>
          </nav>

          <div className="hidden lg:flex items-center gap-5 text-sm">
            <button onClick={() => onEnterConsole('catalog')} className="cursor-pointer hover:text-white transition" style={{ color: '#e5e5e4' }}>
              设备型号库
            </button>
            <button
              onClick={() => onEnterConsole('governance')}
              className="px-5 py-2.5 text-[14px] font-medium border cursor-pointer transition hover:border-[#5b5e68]"
              style={{ background: '#16161a', borderColor: '#383a42', color: '#fcfcfd' }}
            >
              {isAuthenticated ? '返回控制台' : '登录控制台'}
            </button>
          </div>

          <button
            onClick={() => setMobileMenu((v) => !v)}
            aria-label="展开菜单"
            className="lg:hidden w-10 h-10 border flex items-center justify-center cursor-pointer"
            style={{ background: '#16161a', borderColor: '#222325' }}
          >
            ☰
          </button>
        </div>

        {mobileMenu && (
          <div className="lg:hidden border-t px-6 py-5 grid gap-3.5 text-sm" style={{ borderColor: '#222325', background: '#0a0a0c' }}>
            <a href="#panels" onClick={() => setMobileMenu(false)}>
              核心面板
            </a>
            <a href="#workflow" onClick={() => setMobileMenu(false)}>
              治理流程
            </a>
            <a href="#modes" onClick={() => setMobileMenu(false)}>
              运行模式
            </a>
            <a href="#faq" onClick={() => setMobileMenu(false)}>
              运维问答
            </a>
            <button
              onClick={() => onEnterConsole('governance')}
              className="px-5 py-2.5 text-center border font-medium cursor-pointer"
              style={{ background: '#16161a', borderColor: '#383a42', color: '#fcfcfd' }}
            >
              {isAuthenticated ? '返回控制台' : '登录控制台'}
            </button>
          </div>
        )}
      </header>

      <main id="top">
        {/* 2. Hero: Enterprise Operational Scope + Browser-Framed Live Overview with #c8303a Glow */}
        <section className="pt-8 pb-12 sm:pt-12 sm:pb-16 lg:pt-20 lg:pb-24">
          <div className="max-w-[1424px] mx-auto px-4 sm:px-6 grid grid-cols-1 lg:grid-cols-12 gap-10 lg:gap-14 items-center">
            <div className="lg:col-span-6 min-w-0">
              <h1 className="text-[36px] sm:text-[56px] lg:text-[72px] font-medium leading-[1.06] tracking-[-0.03em]" style={{ color: '#faf8f9' }}>
                多城职场基建
                <br />
                一屏可知可控
              </h1>
              <p className="mt-6 max-w-[490px] text-[16px] leading-relaxed" style={{ color: '#e5e5e4' }}>
                面向多城市办公职场与弱电间运维团队，将验收标准、专线台账、手机现场飞检、整改复验与机房实时监测统一收口。
              </p>

              <div className="mt-8 flex flex-wrap gap-3">
                <button
                  onClick={() => onEnterConsole('governance')}
                  className="px-6 py-3 text-[15px] font-medium border cursor-pointer transition hover:border-[#5b5e68]"
                  style={{ background: '#16161a', borderColor: '#383a42', color: '#fcfcfd' }}
                >
                  {isAuthenticated ? '进入工作台' : '登录控制台'}
                </button>
                <a
                  href="#modes"
                  className="px-6 py-3 text-[15px] font-medium border cursor-pointer transition hover:border-[#4a4c52]"
                  style={{ background: 'transparent', borderColor: '#222325', color: '#e5e5e4' }}
                >
                  查看运行模式
                </a>
              </div>

              <div className="mt-7 flex items-center gap-3 text-[14px]" style={{ color: '#d6d6d5' }}>
                <div className="flex items-center">
                  <span className="px-2 py-0.5 border text-[11px] font-mono" style={{ background: '#16161a', borderColor: '#222325' }}>
                    BJ
                  </span>
                  <span className="px-2 py-0.5 border border-l-0 text-[11px] font-mono" style={{ background: '#16161a', borderColor: '#222325' }}>
                    SH
                  </span>
                  <span className="px-2 py-0.5 border border-l-0 text-[11px] font-mono" style={{ background: '#16161a', borderColor: '#222325' }}>
                    SZ
                  </span>
                </div>
                <span>覆盖多城市弱电间 · 20 款标准硬件模型</span>
              </div>

              <div className="mt-9 pt-7 border-t grid grid-cols-2 sm:grid-cols-4 gap-5" style={{ borderColor: '#222325' }}>
                <div>
                  <div className="text-[30px] font-medium tracking-tight tabular-nums">{roomsCount} 座</div>
                  <div className="text-[13px] mt-1" style={{ color: '#d6d6d5' }}>
                    在管弱电间
                  </div>
                </div>
                <div>
                  <div className="text-[30px] font-medium tracking-tight tabular-nums">{coveragePct.toFixed(0)}%</div>
                  <div className="text-[13px] mt-1" style={{ color: '#d6d6d5' }}>
                    90 天飞检覆盖
                  </div>
                </div>
                <div>
                  <div className="text-[30px] font-medium tracking-tight tabular-nums">95%</div>
                  <div className="text-[13px] mt-1" style={{ color: '#d6d6d5' }}>
                    专线消峰核对
                  </div>
                </div>
                <div>
                  <div className="text-[30px] font-medium tracking-tight tabular-nums">&lt;10s</div>
                  <div className="text-[13px] mt-1" style={{ color: '#d6d6d5' }}>
                    双机故障切换
                  </div>
                </div>
              </div>
            </div>

            {/* Browser-framed Console Preview with #c8303a Crimson Glow Behind Frame */}
            <div className="lg:col-span-6 min-w-0 siteward-glow-stage">
              <div className="siteward-browser-frame">
                <div className="h-9 px-3.5 border-b flex items-center justify-between" style={{ background: '#14151a', borderColor: '#222325' }}>
                  <div className="flex gap-1.5">
                    <span className="w-2 h-2 bg-[#34363d] block" />
                    <span className="w-2 h-2 bg-[#34363d] block" />
                    <span className="w-2 h-2 bg-[#34363d] block" />
                  </div>
                  <span className="font-mono text-[11px]" style={{ color: '#d6d6d5' }}>
                    siteward.internal / 风险总览
                  </span>
                </div>
                <div className="p-4 sm:p-5 grid gap-3" style={{ background: '#090a0d' }}>
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                    <div className="p-3 border" style={{ background: '#121315', borderColor: '#222325' }}>
                      <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                        高风险 / 必检职场
                      </div>
                      <div className="text-xl font-semibold tabular-nums mt-1 text-rose-500">
                        {highRiskCount} <span className="text-xs font-normal text-slate-500">/ {roomsCount}</span>
                      </div>
                    </div>
                    <div className="p-3 border" style={{ background: '#121315', borderColor: '#222325' }}>
                      <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                        90 天覆盖率
                      </div>
                      <div className="text-xl font-semibold tabular-nums mt-1 text-emerald-500">{coveragePct.toFixed(1)}%</div>
                    </div>
                    <div className="p-3 border" style={{ background: '#121315', borderColor: '#222325' }}>
                      <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                        待本部复验
                      </div>
                      <div className="text-xl font-semibold tabular-nums mt-1 text-sky-400">{pendingVerify} 单</div>
                    </div>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-12 gap-2.5">
                    <div className="sm:col-span-7 p-3.5 border space-y-2.5" style={{ background: '#121315', borderColor: '#222325' }}>
                      <div className="text-xs font-medium">各职场风险分排行</div>
                      {(overview?.workplaces.slice(0, 4) ?? [
                        { code: 'BJ-B1F', name: '北京 B 弱电间', risk_score: 72, risk_tier: 'critical' },
                        { code: 'SH-2F', name: '上海 2F 弱电间', risk_score: 54, risk_tier: 'high' },
                        { code: 'BJ-A3F', name: '北京 A 弱电间', risk_score: 24, risk_tier: 'medium' },
                        { code: 'SZ-4F', name: '深圳 4F 弱电间', risk_score: 12, risk_tier: 'low' },
                      ]).map((w) => {
                        const barColor =
                          w.risk_tier === 'critical' ? '#f43f5e' : w.risk_tier === 'high' ? '#f59e0b' : w.risk_tier === 'medium' ? '#38bdf8' : '#10b981'
                        return (
                          <div key={w.code} className="space-y-1 text-[11px]">
                            <div className="flex justify-between font-mono">
                              <span className="font-sans" style={{ color: '#e5e5e4' }}>
                                {w.name}
                              </span>
                              <span style={{ color: barColor }}>{w.risk_score} 分</span>
                            </div>
                            <div className="h-1.5" style={{ background: '#1c1e26' }}>
                              <div className="h-full" style={{ width: `${Math.min(100, w.risk_score)}%`, background: barColor }} />
                            </div>
                          </div>
                        )
                      })}
                    </div>

                    <div className="sm:col-span-5 p-3.5 border flex flex-col justify-between gap-2" style={{ background: '#121315', borderColor: '#222325' }}>
                      <div className="text-xs font-medium">汇聚流量与抖动现场</div>
                      <svg viewBox="0 0 220 96" className="w-full h-24">
                        <polyline
                          fill="none"
                          stroke="#6366f1"
                          strokeWidth="2.2"
                          points="0,72 25,64 50,66 75,44 100,49 125,22 150,38 175,30 200,19 220,24"
                        />
                        <polyline
                          fill="none"
                          stroke="#10b981"
                          strokeWidth="1.6"
                          strokeDasharray="3 3"
                          points="0,82 25,78 50,76 75,70 100,72 125,63 150,66 175,60 200,56 220,58"
                        />
                        <circle cx="125" cy="22" r="4" fill="#f43f5e" />
                      </svg>
                      <div className="flex justify-between gap-2 text-[11px] font-mono" style={{ color: '#9ca3af' }}>
                        <span>95峰值: 680M</span>
                        <span className="text-emerald-500">切换: 1.8s</span>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* 3. Hardware & Protocol Compatibility Bar (Replaces SaaS Logo Cloud) */}
        <section className="py-16">
          <div className="max-w-[1424px] mx-auto px-6">
            <p className="text-center text-sm mb-8" style={{ color: '#d6d6d5' }}>
              通过声明式 YAML 物模型与三层协议回退，兼容以下主流基础设施与现有监控源
            </p>
            <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-6 items-center text-[15px] font-medium" style={{ color: '#d6d6d5' }}>
              <div className="flex items-center justify-center gap-2.5 opacity-85">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><rect width="7" height="16" /><rect x="9" y="5" width="7" height="11" /></svg>
                <span>Huawei VRP</span>
              </div>
              <div className="flex items-center justify-center gap-2.5 opacity-85">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><polygon points="0,16 8,0 16,16" /></svg>
                <span>Cisco IOS/NX</span>
              </div>
              <div className="flex items-center justify-center gap-2.5 opacity-85">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><rect x="1" y="1" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="2" /><rect x="5" y="5" width="6" height="6" /></svg>
                <span>H3C Comware</span>
              </div>
              <div className="flex items-center justify-center gap-2.5 opacity-85">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><rect width="16" height="4" /><rect y="6" width="11" height="4" /><rect y="12" width="16" height="4" /></svg>
                <span>APC / Vertiv</span>
              </div>
              <div className="flex items-center justify-center gap-2.5 opacity-85">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><polygon points="0,0 16,0 8,16" /></svg>
                <span>Zabbix / HA</span>
              </div>
              <div className="flex items-center justify-center gap-2.5 opacity-85">
                <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><rect width="6" height="6" /><rect x="10" width="6" height="6" /><rect x="5" y="10" width="6" height="6" /></svg>
                <span>SNMP / Modbus</span>
              </div>
            </div>
          </div>
        </section>

        {/* 4. Three Alternating Core Operational Panels */}
        <section className="pt-14 pb-16 lg:pt-32 lg:pb-24" id="panels">
          <div className="max-w-[1424px] mx-auto px-4 sm:px-6">
            <div className="max-w-[660px] mx-auto text-center mb-10 sm:mb-16">
              <h2 className="text-[26px] sm:text-[32px] lg:text-[42px] font-medium leading-[1.15] tracking-[-0.025em]">
                治理为主、监控佐证的一体化控制台
              </h2>
              <p className="mt-4 text-[16px]" style={{ color: '#e5e5e4' }}>
                把分散在表格、聊天群与独立网管里的巡检、资产、告警和月报沉淀进同一套可审计台账。
              </p>
            </div>

            <div className="grid gap-14 lg:gap-24">
              {/* Row 1: Field Inspection & Access Audit */}
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-16 items-center">
                <div className="lg:col-span-6 min-w-0 siteward-browser-frame">
                  <div className="h-9 px-3.5 border-b flex items-center justify-between" style={{ background: '#14151a', borderColor: '#222325' }}>
                    <div className="flex gap-1.5">
                      <span className="w-2 h-2 bg-[#34363d] block" />
                      <span className="w-2 h-2 bg-[#34363d] block" />
                      <span className="w-2 h-2 bg-[#34363d] block" />
                    </div>
                    <span className="font-mono text-[11px]" style={{ color: '#d6d6d5' }}>
                      siteward.internal / 现场飞检
                    </span>
                  </div>
                  <div className="p-4 grid gap-2.5" style={{ background: '#090a0d' }}>
                    <div className="p-3 border flex items-center justify-between gap-3" style={{ background: '#121315', borderColor: '#222325' }}>
                      <span className="text-xs">CHK-01 · 双线主备切换实测</span>
                      <span className="px-2 py-0.5 text-[11px] font-mono bg-emerald-500/15 text-emerald-500 shrink-0">通过 · 1.8 秒</span>
                    </div>
                    <div className="p-3 border flex items-center justify-between gap-3" style={{ background: '#121315', borderColor: '#222325' }}>
                      <span className="text-xs">CHK-02 · 门禁权限与离职名单交叉核对</span>
                      <span className="px-2 py-0.5 text-[11px] font-mono bg-rose-500/20 text-rose-400 shrink-0">异常 2 人</span>
                    </div>
                    <div className="p-3 border flex items-center justify-between gap-3" style={{ background: '#121315', borderColor: '#222325' }}>
                      <span className="text-xs">CHK-03 · 电池后备续航实测（3F 交易区）</span>
                      <span className="px-2 py-0.5 text-[11px] font-mono bg-amber-500/20 text-amber-400 shrink-0">42 / 45 分钟</span>
                    </div>
                  </div>
                </div>

                <div className="lg:col-span-6 space-y-4">
                  <h3 className="text-[28px] lg:text-[32px] font-medium leading-tight tracking-[-0.02em]">风险分驱动飞检与手机拍照取证</h3>
                  <p className="text-[16px] max-w-[460px]" style={{ color: '#e5e5e4' }}>
                    依据逾期整改、近期故障、专线冗余与超期未检天数自动排序本月必检职场。现场打开手机端即可拍照直传、扫码核对、导入门禁名单比对并一键转整改单。
                  </p>
                  <button onClick={() => onEnterConsole('inspections')} className="text-sm font-medium cursor-pointer hover:underline">
                    进入现场飞检模块 →
                  </button>
                </div>
              </div>

              {/* Row 2: 42U Rack Elevation & A/B Power Redundancy */}
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-10 lg:gap-16 items-center">
                <div className="lg:col-span-6 space-y-4 order-2 lg:order-1">
                  <h3 className="text-[28px] lg:text-[32px] font-medium leading-tight tracking-[-0.02em]">机房平面图、42U 机柜与伪双电排查</h3>
                  <p className="text-[16px] max-w-[460px]" style={{ color: '#e5e5e4' }}>
                    提供状态、温度热力、功率负载与 U 位利用率四图层机房平面，直观展示华为/思科/APC 矢量面板与跳线记录，自动识别 A/B 双路误接同一台 UPS 的伪双电源单点风险。
                  </p>
                  <button onClick={() => onEnterConsole('room')} className="text-sm font-medium cursor-pointer hover:underline">
                    查看机房与机柜图 →
                  </button>
                </div>

                <div className="lg:col-span-6 min-w-0 order-1 lg:order-2 siteward-browser-frame">
                  <div className="h-9 px-3.5 border-b flex items-center justify-between" style={{ background: '#14151a', borderColor: '#222325' }}>
                    <div className="flex gap-1.5">
                      <span className="w-2 h-2 bg-[#34363d] block" />
                      <span className="w-2 h-2 bg-[#34363d] block" />
                      <span className="w-2 h-2 bg-[#34363d] block" />
                    </div>
                    <span className="font-mono text-[11px]" style={{ color: '#d6d6d5' }}>
                      siteward.internal / 机房与供电核查
                    </span>
                  </div>
                  <div className="p-4 grid grid-cols-1 sm:grid-cols-2 gap-3" style={{ background: '#090a0d' }}>
                    <div className="p-3 border space-y-2" style={{ background: '#121315', borderColor: '#222325' }}>
                      <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                        42U 机柜设备
                      </div>
                      <div className="px-2 py-1.5 bg-[#1a1d24] border-l-2 border-rose-500 flex justify-between gap-2 text-[11px] font-mono">
                        <span>BJ-A3F-SW01</span>
                        <span className="text-emerald-500 shrink-0">24/24 UP</span>
                      </div>
                      <div className="px-2 py-1.5 bg-[#1a1d24] border-l-2 border-cyan-400 flex justify-between gap-2 text-[11px] font-mono">
                        <span>BJ-A3F-FW01</span>
                        <span className="text-emerald-500 shrink-0">主用</span>
                      </div>
                      <div className="px-2 py-2 bg-[#1a1d24] border-l-2 border-emerald-500 flex justify-between gap-2 text-[11px] font-mono">
                        <span>APC SRT10K</span>
                        <span className="text-sky-400 shrink-0">负载 44%</span>
                      </div>
                    </div>
                    <div className="p-3 border space-y-2" style={{ background: '#121315', borderColor: '#222325' }}>
                      <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                        双路供电与跳线审计
                      </div>
                      <div className="p-2 border text-[11px] text-rose-300" style={{ background: 'rgba(244,63,94,0.08)', borderColor: 'rgba(244,63,94,0.4)' }}>
                        伪双电源预警：SW01 A/B 两路均接 UPS-A
                      </div>
                      <div className="p-2 border text-[11px] text-emerald-300" style={{ background: 'rgba(16,185,129,0.08)', borderColor: 'rgba(16,185,129,0.35)' }}>
                        CAB-BJ-TRK-01 跳线标签现场已复核
                      </div>
                    </div>
                  </div>
                </div>
              </div>

              {/* Row 3: 95th Billing, on_anomaly ISP Evidence & Monthly Report */}
              <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 lg:gap-16 items-center">
                <div className="lg:col-span-6 min-w-0 siteward-browser-frame">
                  <div className="h-9 px-3.5 border-b flex items-center justify-between" style={{ background: '#14151a', borderColor: '#222325' }}>
                    <div className="flex gap-1.5">
                      <span className="w-2 h-2 bg-[#34363d] block" />
                      <span className="w-2 h-2 bg-[#34363d] block" />
                      <span className="w-2 h-2 bg-[#34363d] block" />
                    </div>
                    <span className="font-mono text-[11px]" style={{ color: '#d6d6d5' }}>
                      siteward.internal / 专线与月报
                    </span>
                  </div>
                  <div className="p-4 grid gap-2.5" style={{ background: '#090a0d' }}>
                    <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 text-xs">
                      <div className="p-3 border" style={{ background: '#121315', borderColor: '#222325' }}>
                        <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                          消峰前峰值
                        </div>
                        <div className="text-base font-mono mt-1">820 Mbps</div>
                      </div>
                      <div className="p-3 border" style={{ background: '#121315', borderColor: '#222325' }}>
                        <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                          95 消峰计费
                        </div>
                        <div className="text-base font-mono text-sky-400 mt-1">680 Mbps</div>
                      </div>
                      <div className="p-3 border" style={{ background: '#121315', borderColor: '#222325' }}>
                        <div className="text-[11px]" style={{ color: '#9ca3af' }}>
                          秒级异常现场
                        </div>
                        <div className="text-base font-mono text-rose-400 mt-1">5% 丢包留存</div>
                      </div>
                    </div>
                    <div className="p-3 border font-mono text-[11px] leading-relaxed" style={{ background: '#121315', borderColor: '#222325', color: '#cbd5e1' }}>
                      # 多城市职场基础设施治理月报（2026-12）
                      <br />
                      90天滚动飞检覆盖：{coveragePct.toFixed(1)}% · 外部同步：Zabbix 成功
                    </div>
                  </div>
                </div>

                <div className="lg:col-span-6 space-y-4">
                  <h3 className="text-[28px] lg:text-[32px] font-medium leading-tight tracking-[-0.02em]">治理月报、合规证据包与 89 款硬件型号库</h3>
                  <p className="text-[16px] max-w-[460px]" style={{ color: '#e5e5e4' }}>
                    按自然月一键生成 PDF 治理汇报与带 SHA-256 清单的审计证据包 ZIP，同步结合 89 款多形态硬件型号库识别超期服役（EOL）、单电源与机柜承重风险。
                  </p>
                  <button onClick={() => onEnterConsole('catalog')} className="text-sm font-medium cursor-pointer hover:underline">
                    浏览设备型号中心 →
                  </button>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* 5. Operational Loop Process (3 connected steps) */}
        <section className="pt-20 pb-20 lg:pt-28 lg:pb-24" id="workflow">
          <div className="max-w-[1424px] mx-auto px-6 grid grid-cols-1 lg:grid-cols-12 gap-12 lg:gap-16 items-start">
            <div className="lg:col-span-5">
              <h2 className="text-[32px] lg:text-[42px] font-medium leading-[1.12] tracking-[-0.025em]">三步跑通职场治理闭环</h2>
              <p className="mt-4 text-[16px]" style={{ color: '#e5e5e4' }}>
                从“没有台账、靠表格救火”平滑过渡到“标准可审、现场有据、整改闭环、监控可插拔”。
              </p>
            </div>

            <div className="lg:col-span-7 relative grid gap-10 before:content-[''] before:absolute before:left-[17px] before:top-4 before:bottom-4 before:w-px before:bg-[#222325]">
              {[
                ['1', '制定标准与维护台账', '发布网络、供电、门禁、布线验收细则模板；维护多城职场专线、供应商 SLA、UPS 保障工位及打印机台账。'],
                ['2', '风险排程与现场/同步取证', '按风险分执行手机端现场打卡与拍照，或通过 CSV 与外部监控接口同步告警和 95 峰值数据。'],
                ['3', '隔离整改、复验与月度汇报', '属地与供应商在各自权限内提交整改照片，本部评审通过闭环并导出月报，逾期事项钉钉 @责任人升级。'],
              ].map(([num, title, desc]) => (
                <div key={num} className="relative grid grid-cols-[36px_1fr] gap-5 items-start">
                  <div className="w-9 h-9 flex items-center justify-center text-sm font-semibold relative z-10" style={{ background: '#faf8f9', color: '#040404' }}>
                    {num}
                  </div>
                  <div>
                    <h3 className="text-xl font-medium">{title}</h3>
                    <p className="mt-1.5 text-[15px]" style={{ color: '#e5e5e4' }}>
                      {desc}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* 6. Role Accountability Boundaries (Replaces SaaS Testimonials) */}
        <section className="pt-20 pb-20 lg:pt-28 lg:pb-24">
          <div className="max-w-[1424px] mx-auto px-6">
            <h2 className="text-[32px] lg:text-[42px] font-medium leading-[1.12] tracking-[-0.025em]">
              按职责与归属范围严格隔离的操作边界
            </h2>
            <p className="mt-7 text-[24px] lg:text-[30px] font-medium leading-[1.3] tracking-[-0.02em] max-w-[880px]" style={{ color: '#faf8f9' }}>
              所有界面与接口按「角色 + 职场/供应商归属」双重校验，关键操作留存审计日志，配置查看严格保持只读历史对比。
            </p>

            <div className="mt-10 grid grid-cols-1 md:grid-cols-2 gap-6">
              <div className="p-8 border flex flex-col justify-between gap-6" style={{ background: '#121315', borderColor: '#222325' }}>
                <div className="space-y-3">
                  <div className="text-base font-medium">内部治理团队（管理员 · 本部评审 · 职场负责人）</div>
                  <p className="text-[15px] leading-relaxed" style={{ color: '#e5e5e4' }}>
                    管理员统筹全局设备、调度与通知规则；本部评审把关检查模板发布与整改复验；属地负责人仅管理授权职场内的台账、现场巡检与故障登记。
                  </p>
                </div>
                <div className="text-xs font-mono" style={{ color: '#d6d6d5' }}>
                  admin · reviewer · site_owner · viewer
                </div>
              </div>

              <div className="p-8 border flex flex-col justify-between gap-6" style={{ background: '#121315', borderColor: '#222325' }}>
                <div className="space-y-3">
                  <div className="text-base font-medium">外部维保供应商（严格单点隔离）</div>
                  <p className="text-[15px] leading-relaxed" style={{ color: '#e5e5e4' }}>
                    供应商登录后界面自动隐藏无关机房与管理菜单，仅可查看并提交指派给本司的整改单与现场照片，数据库查询层彻底阻断跨供应商越权读取。
                  </p>
                </div>
                <div className="text-xs font-mono" style={{ color: '#d6d6d5' }}>
                  vendor（vendor_id 强绑定隔离）
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* 7. 3 Deployment Modes (Replaces SaaS Pricing; middle card highlighted with 1px white rim) */}
        <section className="pt-20 pb-20 lg:pt-28 lg:pb-24" id="modes">
          <div className="max-w-[1424px] mx-auto px-6">
            <div className="max-w-[660px] mx-auto text-center mb-14">
              <h2 className="text-[32px] lg:text-[42px] font-medium leading-[1.12] tracking-[-0.025em]">按需启用的三种部署运行模式</h2>
              <p className="mt-4 text-[16px]" style={{ color: '#e5e5e4' }}>
                先零负担上线治理工作流，有条件后再渐进挂载外部监控同步或双节点高可用集群。
              </p>
            </div>

            <div className="grid grid-cols-1 lg:grid-cols-3 gap-6 items-stretch">
              <div className="p-8 border flex flex-col justify-between gap-7" style={{ background: '#121315', borderColor: '#222325' }}>
                <div>
                  <div className="text-base font-medium" style={{ color: '#e5e5e4' }}>
                    极简治理模式
                  </div>
                  <div className="text-[34px] font-medium tracking-tight mt-2">仅 PostgreSQL</div>
                  <p className="text-sm mt-2" style={{ color: '#d6d6d5' }}>
                    零时序库与消息队列维护成本。
                  </p>
                  <ul className="mt-6 space-y-3 text-sm" style={{ color: '#e5e5e4' }}>
                    <li>✓ 多城市职场与专线/UPS/打印机台账</li>
                    <li>✓ 风险评分驱动本月飞检计划</li>
                    <li>✓ 手机现场打卡、拍照与门禁离职核对</li>
                    <li>✓ 整改闭环、跨职场复盘与月报导出</li>
                    <li>✓ 五类角色及职场/供应商数据隔离</li>
                  </ul>
                </div>
                <button
                  onClick={() => onEnterConsole('governance')}
                  className="w-full py-3 border text-sm font-medium cursor-pointer"
                  style={{ background: '#16161a', borderColor: '#222325', color: '#fcfcfd' }}
                >
                  进入治理工作台
                </button>
              </div>

              <div className="p-8 border flex flex-col justify-between gap-7 relative" style={{ background: '#121315', borderColor: '#faf8f9' }}>
                <span className="absolute top-5 right-5 px-2.5 py-1 text-[11px] font-semibold" style={{ background: '#faf8f9', color: '#040404' }}>
                  推荐
                </span>
                <div>
                  <div className="text-base font-medium" style={{ color: '#faf8f9' }}>
                    混合数据同步模式
                  </div>
                  <div className="text-[34px] font-medium tracking-tight mt-2">PG + 外部对接</div>
                  <p className="text-sm mt-2" style={{ color: '#d6d6d5' }}>
                    复用现有监控与表格数据作为飞检佐证。
                  </p>
                  <ul className="mt-6 space-y-3 text-sm" style={{ color: '#e5e5e4' }}>
                    <li>✓ 包含极简治理模式全部功能</li>
                    <li>✓ CSV 批量导入专线状态与主备切换耗时</li>
                    <li>✓ 对接 Zabbix / HA / dcim-v3（带水位线保护）</li>
                    <li>✓ 专线 95 消峰核对与秒级异常留存</li>
                    <li>✓ 个人手机维护与钉钉 @责任人推送</li>
                  </ul>
                </div>
                <button
                  onClick={() => onEnterConsole('ledger')}
                  className="w-full py-3 border text-sm font-medium cursor-pointer"
                  style={{ background: '#16161a', borderColor: '#383a42', color: '#fcfcfd' }}
                >
                  查看台账与同步面板
                </button>
              </div>

              <div className="p-8 border flex flex-col justify-between gap-7" style={{ background: '#121315', borderColor: '#222325' }}>
                <div>
                  <div className="text-base font-medium" style={{ color: '#e5e5e4' }}>
                    可选高可用与遥测扩展模式
                  </div>
                  <div className="text-[34px] font-medium tracking-tight mt-2">PG + 可插拔遥测</div>
                  <p className="text-sm mt-2" style={{ color: '#d6d6d5' }}>
                    默认零时序负担，需要重点机房秒级采集时按需开启。
                  </p>
                  <ul className="mt-6 space-y-3 text-sm" style={{ color: '#e5e5e4' }}>
                    <li>✓ 单 PostgreSQL 默认启动，分钟级落地职场治理与 DCIM</li>
                    <li>✓ 内置 89 款 28 厂商硬件型号库 + NetBox YAML 导入</li>
                    <li>✓ 兼容 Prometheus / Zabbix / Webhook 外部告警接入</li>
                    <li>✓ 按需开启 VictoriaMetrics + NATS 实时采集与消警</li>
                    <li>✓ 双机 PG 租约防脑裂 + 加密异地备份与演练校验</li>
                  </ul>
                </div>
                <button
                  onClick={() => onEnterConsole('catalog')}
                  className="w-full py-3 border text-sm font-medium cursor-pointer"
                  style={{ background: 'transparent', borderColor: '#222325', color: '#e5e5e4' }}
                >
                  打开设备型号中心与台账
                </button>
              </div>
            </div>
          </div>
        </section>

        {/* 8. Admin FAQ (6 expandable multi-open questions) */}
        <section className="pt-20 pb-24 lg:pt-28 lg:pb-28" id="faq">
          <div className="max-w-[1424px] mx-auto px-6 grid grid-cols-1 lg:grid-cols-12 gap-12 lg:gap-16 items-start">
            <div className="lg:col-span-4">
              <h2 className="text-[32px] lg:text-[42px] font-medium leading-[1.12] tracking-[-0.025em]">运维常见疑问</h2>
              <p className="mt-4 mb-5 text-[16px]" style={{ color: '#e5e5e4' }}>
                关于部署架构、权限边界、NAT 穿透与统计口径的直接说明。
              </p>
              <button onClick={() => onEnterConsole('governance')} className="text-sm font-medium cursor-pointer hover:underline">
                打开控制台自检 →
              </button>
            </div>

            <div className="lg:col-span-8 border-t" style={{ borderColor: '#222325' }}>
              {FAQ_ITEMS.map((item, idx) => {
                const isOpen = Boolean(openFaq[idx])
                return (
                  <div key={item.q} className="border-b" style={{ borderColor: '#222325' }}>
                    <button
                      onClick={() => toggleFaq(idx)}
                      aria-expanded={isOpen}
                      className="w-full py-5 flex items-center justify-between gap-4 text-left text-[17px] font-medium cursor-pointer"
                    >
                      <span>{item.q}</span>
                      <span
                        className="w-7 h-7 border flex items-center justify-center shrink-0 text-base"
                        style={{ background: '#121315', borderColor: '#222325', color: '#e5e5e4' }}
                      >
                        {isOpen ? '−' : '+'}
                      </span>
                    </button>
                    {isOpen && (
                      <div className="pb-5 pr-10 text-[15px] leading-relaxed" style={{ color: '#e5e5e4' }}>
                        {item.a}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          </div>
        </section>

        {/* 9. Closing Inverted High-Contrast Banner */}
        <section className="py-20 lg:py-24" style={{ background: '#efedef', color: '#040404' }}>
          <div className="max-w-[1424px] mx-auto px-6 flex flex-wrap items-center justify-between gap-7">
            <h2 className="text-[34px] lg:text-[44px] font-medium leading-[1.08] tracking-[-0.025em] max-w-[640px]">
              让每一座职场的弱电间都经得起飞检。
            </h2>
            <div className="flex flex-wrap gap-3">
              <button
                onClick={() => onEnterConsole('governance')}
                className="px-6 py-3 text-[15px] font-medium cursor-pointer"
                style={{ background: '#040404', color: '#efedef' }}
              >
                进入工作台
              </button>
              <button
                onClick={() => onEnterConsole('catalog')}
                className="px-6 py-3 text-[15px] font-medium border cursor-pointer"
                style={{ background: 'transparent', borderColor: '#a4a2a6', color: '#040404' }}
              >
                查看硬件型号库
              </button>
            </div>
          </div>
        </section>
      </main>

      {/* 10. Footer */}
      <footer className="pt-20 pb-12" style={{ background: '#0a0a0c' }}>
        <div className="max-w-[1424px] mx-auto px-6">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-12 gap-10">
            <div className="lg:col-span-5">
              <div className="inline-flex items-center gap-3 text-[17px] font-medium">
                <SiteWardLogo size={22} />
                <span>SiteWard</span>
              </div>
              <p className="mt-3.5 text-sm max-w-[300px]" style={{ color: '#d6d6d5' }}>
                多城市职场基础设施治理、2D 机房机柜台账与可插拔实时监控平台。
              </p>
            </div>

            <div className="lg:col-span-2 space-y-3">
              <div className="text-[13px] font-medium">治理工作流</div>
              <div className="grid gap-2 text-sm" style={{ color: '#d6d6d5' }}>
                <button onClick={() => onEnterConsole('governance')} className="text-left cursor-pointer hover:text-white">
                  风险总览
                </button>
                <button onClick={() => onEnterConsole('checklists')} className="text-left cursor-pointer hover:text-white">
                  验收标准
                </button>
                <button onClick={() => onEnterConsole('inspections')} className="text-left cursor-pointer hover:text-white">
                  现场飞检
                </button>
                <button onClick={() => onEnterConsole('rectifications')} className="text-left cursor-pointer hover:text-white">
                  整改跟踪
                </button>
              </div>
            </div>

            <div className="lg:col-span-2 space-y-3">
              <div className="text-[13px] font-medium">资产与监控</div>
              <div className="grid gap-2 text-sm" style={{ color: '#d6d6d5' }}>
                <button onClick={() => onEnterConsole('room')} className="text-left cursor-pointer hover:text-white">
                  机房与机柜
                </button>
                <button onClick={() => onEnterConsole('ledger')} className="text-left cursor-pointer hover:text-white">
                  专线与 95 峰值
                </button>
                <button onClick={() => onEnterConsole('catalog')} className="text-left cursor-pointer hover:text-white">
                  设备型号库
                </button>
                <button onClick={() => onEnterConsole('alarms')} className="text-left cursor-pointer hover:text-white">
                  实时告警
                </button>
              </div>
            </div>

            <div className="lg:col-span-3 space-y-3">
              <div className="text-[13px] font-medium">系统与文档</div>
              <div className="grid gap-2 text-sm" style={{ color: '#d6d6d5' }}>
                <a href="#modes" className="hover:text-white">
                  三种部署运行模式
                </a>
                <a href="#faq" className="hover:text-white">
                  架构与 NAT 推模式说明
                </a>
                <button onClick={() => onEnterConsole('incidents')} className="text-left cursor-pointer hover:text-white">
                  月度治理报告导出
                </button>
                <button onClick={() => onEnterConsole('system')} className="text-left cursor-pointer hover:text-white">
                  节点状态与通知设置
                </button>
              </div>
            </div>
          </div>

          <div
            className="mt-12 pt-6 border-t flex flex-wrap items-center justify-between gap-4 text-[13px]"
            style={{ borderColor: '#222325', color: '#d6d6d5' }}
          >
            <span>© 2026 SiteWard · Workplace Infrastructure Governance</span>
            <div className="flex gap-5">
              <a href="#panels" className="hover:text-white">
                功能清单
              </a>
              <button onClick={() => onEnterConsole('system')} className="cursor-pointer hover:text-white">
                节点健康
              </button>
              <a href="#faq" className="hover:text-white">
                运维文档
              </a>
            </div>
          </div>
        </div>
      </footer>
    </div>
  )
}
