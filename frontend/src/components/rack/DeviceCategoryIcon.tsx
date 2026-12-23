import {
  Activity,
  BatteryCharging,
  BatteryFull,
  Cable,
  Cpu,
  Disc3,
  Droplets,
  HardDrive,
  KeyRound,
  Network,
  PlugZap,
  Radio,
  Router,
  Server,
  Shield,
  Thermometer,
  Video,
  Wifi,
} from 'lucide-react'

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
    case 'ups':
      return { label: 'UPS主机', color: '#10b981', bg: 'rgba(16,185,129,0.15)', Icon: BatteryCharging }
    case 'ups_battery':
      return { label: 'UPS电池', color: '#34d399', bg: 'rgba(52,211,153,0.16)', Icon: BatteryFull }
    case 'pdu':
      return { label: 'PDU', color: '#34d399', bg: 'rgba(52,211,153,0.14)', Icon: PlugZap }
    case 'ap':
      return { label: '无线 AP', color: '#38bdf8', bg: 'rgba(56,189,248,0.14)', Icon: Wifi }
    case 'ac':
      return { label: '无线 AC', color: '#2dd4bf', bg: 'rgba(45,212,191,0.15)', Icon: Radio }
    case 'odf':
      return { label: 'ODF配线架', color: '#fbbf24', bg: 'rgba(251,191,36,0.14)', Icon: Cable }
    case 'temp_humi':
      return { label: '温湿度', color: '#fbbf24', bg: 'rgba(251,191,36,0.14)', Icon: Thermometer }
    case 'water_leak':
      return { label: '水浸', color: '#f43f5e', bg: 'rgba(244,63,94,0.16)', Icon: Droplets }
    case 'io_module':
      return { label: '动环IO', color: '#2dd4bf', bg: 'rgba(45,212,191,0.14)', Icon: Cpu }
    case 'gateway':
      return { label: '协议网关', color: '#22d3ee', bg: 'rgba(34,211,238,0.14)', Icon: Cpu }
    case 'access_control':
      return { label: '门禁', color: '#c084fc', bg: 'rgba(192,132,252,0.14)', Icon: KeyRound }
    case 'camera':
      return { label: '监控摄像', color: '#38bdf8', bg: 'rgba(56,189,248,0.15)', Icon: Video }
    case 'nvr':
      return { label: 'NVR录像机', color: '#818cf8', bg: 'rgba(129,140,248,0.16)', Icon: Disc3 }
    case 'storage':
      return { label: '存储', color: '#818cf8', bg: 'rgba(129,140,248,0.14)', Icon: HardDrive }
    default:
      return { label: '设备', color: '#94a3b8', bg: 'rgba(148,163,184,0.14)', Icon: Activity }
  }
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
