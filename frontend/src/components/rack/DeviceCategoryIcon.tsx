import {
  Activity,
  AlignJustify,
  BatteryCharging,
  BatteryFull,
  Cable,
  Cpu,
  Disc3,
  Droplets,
  HardDrive,
  KeyRound,
  Layers,
  Minus,
  Monitor,
  Network,
  PlugZap,
  Radio,
  Router,
  Server,
  Shield,
  Square,
  Thermometer,
  Video,
  Wifi,
} from 'lucide-react'

// eslint-disable-next-line react-refresh/only-export-components
export const DEVICE_CATEGORY_GROUPS: Array<{
  group: string
  items: Array<{ value: string; label: string; passive?: boolean }>
}> = [
  {
    group: '网络与安全',
    items: [
      { value: 'switch', label: '交换机' },
      { value: 'router', label: '路由器' },
      { value: 'firewall', label: '防火墙' },
      { value: 'ac', label: '无线 AC' },
      { value: 'ap', label: '无线 AP' },
    ],
  },
  {
    group: '计算与存储',
    items: [
      { value: 'server', label: '服务器' },
      { value: 'storage', label: '存储 / NAS' },
      { value: 'kvm', label: 'KVM 控制台' },
    ],
  },
  {
    group: '供配电',
    items: [
      { value: 'ups', label: 'UPS 主机' },
      { value: 'ups_battery', label: 'UPS 电池' },
      { value: 'pdu', label: 'PDU 排插' },
    ],
  },
  {
    group: '机柜布线与附件 (无源)',
    items: [
      { value: 'patch_panel', label: '配线架', passive: true },
      { value: 'odf', label: 'ODF 光纤配线架', passive: true },
      { value: 'cable_manager', label: '理线架', passive: true },
      { value: 'blank_panel', label: '盲板', passive: true },
      { value: 'shelf', label: '承重托盘', passive: true },
    ],
  },
  {
    group: '安防与动环',
    items: [
      { value: 'access_control', label: '门禁控制器' },
      { value: 'camera', label: '监控摄像' },
      { value: 'nvr', label: 'NVR 录像机' },
      { value: 'temp_humi', label: '温湿度传感' },
      { value: 'water_leak', label: '水浸传感' },
      { value: 'io_module', label: '动环 IO' },
      { value: 'gateway', label: '协议网关' },
    ],
  },
]

// eslint-disable-next-line react-refresh/only-export-components
export function isPassiveCategory(category?: string): boolean {
  return ['patch_panel', 'cable_manager', 'blank_panel', 'shelf', 'odf'].includes((category || '').toLowerCase())
}

// eslint-disable-next-line react-refresh/only-export-components
export function categoryMeta(category?: string): {
  label: string
  color: string
  bg: string
  Icon: typeof Network
} {
  switch (category) {
    case 'switch':
      return { label: '交换机', color: '#38bdf8', bg: 'rgba(56,189,248,0.14)', Icon: Network }
    case 'router':
      return { label: '路由器', color: '#a78bfa', bg: 'rgba(167,139,250,0.14)', Icon: Router }
    case 'firewall':
      return { label: '防火墙', color: '#fb7185', bg: 'rgba(251,113,133,0.14)', Icon: Shield }
    case 'server':
      return { label: '服务器', color: '#60a5fa', bg: 'rgba(96,165,250,0.14)', Icon: Server }
    case 'storage':
      return { label: '存储 / NAS', color: '#818cf8', bg: 'rgba(129,140,248,0.14)', Icon: HardDrive }
    case 'kvm':
      return { label: 'KVM 控制台', color: '#38bdf8', bg: 'rgba(56,189,248,0.12)', Icon: Monitor }
    case 'ups':
      return { label: 'UPS 主机', color: '#10b981', bg: 'rgba(16,185,129,0.15)', Icon: BatteryCharging }
    case 'ups_battery':
      return { label: 'UPS 电池', color: '#34d399', bg: 'rgba(52,211,153,0.16)', Icon: BatteryFull }
    case 'pdu':
      return { label: 'PDU', color: '#34d399', bg: 'rgba(52,211,153,0.14)', Icon: PlugZap }
    case 'patch_panel':
      return { label: '配线架', color: '#f59e0b', bg: 'rgba(245,158,11,0.14)', Icon: Layers }
    case 'odf':
      return { label: 'ODF 配线架', color: '#fbbf24', bg: 'rgba(251,191,36,0.14)', Icon: Cable }
    case 'cable_manager':
      return { label: '理线架', color: '#94a3b8', bg: 'rgba(148,163,184,0.14)', Icon: AlignJustify }
    case 'blank_panel':
      return { label: '盲板', color: '#64748b', bg: 'rgba(100,116,139,0.14)', Icon: Square }
    case 'shelf':
      return { label: '承重托盘', color: '#94a3b8', bg: 'rgba(148,163,184,0.14)', Icon: Minus }
    case 'ap':
      return { label: '无线 AP', color: '#38bdf8', bg: 'rgba(56,189,248,0.14)', Icon: Wifi }
    case 'ac':
      return { label: '无线 AC', color: '#2dd4bf', bg: 'rgba(45,212,191,0.15)', Icon: Radio }
    case 'temp_humi':
      return { label: '温湿度', color: '#fbbf24', bg: 'rgba(251,191,36,0.14)', Icon: Thermometer }
    case 'water_leak':
      return { label: '水浸', color: '#f43f5e', bg: 'rgba(244,63,94,0.16)', Icon: Droplets }
    case 'io_module':
      return { label: '动环 IO', color: '#2dd4bf', bg: 'rgba(45,212,191,0.14)', Icon: Cpu }
    case 'gateway':
      return { label: '协议网关', color: '#22d3ee', bg: 'rgba(34,211,238,0.14)', Icon: Cpu }
    case 'access_control':
      return { label: '门禁', color: '#c084fc', bg: 'rgba(192,132,252,0.14)', Icon: KeyRound }
    case 'camera':
      return { label: '监控摄像', color: '#38bdf8', bg: 'rgba(56,189,248,0.15)', Icon: Video }
    case 'nvr':
      return { label: 'NVR 录像机', color: '#818cf8', bg: 'rgba(129,140,248,0.16)', Icon: Disc3 }
    default:
      return { label: '设备', color: '#94a3b8', bg: 'rgba(148,163,184,0.14)', Icon: Activity }
  }
}

// eslint-disable-next-line react-refresh/only-export-components
export const FORM_FACTOR_OPTIONS: Array<{
  value: 'rack' | 'tower' | 'floor_cabinet' | 'desktop' | 'wall_ceiling'
  label: string
  short: string
  color: string
}> = [
  { value: 'rack', label: '标准机架式 (Rack)', short: '机架式', color: '#38bdf8' },
  { value: 'tower', label: '塔式立放 (Tower)', short: '塔式', color: '#f59e0b' },
  { value: 'floor_cabinet', label: '独立落地柜 (Floor Cabinet)', short: '落地柜', color: '#10b981' },
  { value: 'desktop', label: '桌面/托盘式 (Desktop)', short: '桌面', color: '#a78bfa' },
  { value: 'wall_ceiling', label: '吸顶/壁挂式 (Wall/Ceiling)', short: '吸顶/壁挂', color: '#2dd4bf' },
]

// eslint-disable-next-line react-refresh/only-export-components
export function formFactorMeta(formFactor?: string, uSize?: number) {
  const ff = formFactor || (uSize && uSize > 0 ? 'rack' : 'rack')
  return (
    FORM_FACTOR_OPTIONS.find((item) => item.value === ff) || {
      value: 'rack' as const,
      label: '标准机架式 (Rack)',
      short: '机架式',
      color: '#38bdf8',
    }
  )
}

export function DeviceCategoryIcon({ category, size = 14 }: { category?: string; size?: number }) {
  const { color, bg, label, Icon } = categoryMeta(category)
  return (
    <span
      title={label}
      className="inline-flex items-center justify-center shrink-0 border"
      style={{
        width: size + 10,
        height: size + 10,
        background: bg,
        borderColor: color,
        color,
      }}
    >
      <Icon size={size} />
    </span>
  )
}
