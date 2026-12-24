import { useState, type ChangeEvent } from 'react'
import { useMutation } from '@tanstack/react-query'
import { api, type DeviceImportResult } from '../../api/client'
import { ModalShell } from '../ui/ModalShell'

interface Props {
  defaultRoomId: string
  defaultRoomName?: string
  onClose: () => void
  onImported: (created: number) => void
}

const SAMPLE_PLACEHOLDER = `name,room_code,rack_code,u_position,profile_slug,mgmt_ip,asset_tag,serial_number,status,mount_face
CORE-SW-01,,R01,42,cisco-c9300-48p,10.10.0.11,AST-2026-001,SN-SW-0001,online,front`

export function DeviceBatchImportModal({ defaultRoomId, defaultRoomName, onClose, onImported }: Props) {
  const [csvText, setCsvText] = useState('')
  const [result, setResult] = useState<DeviceImportResult | null>(null)
  const [errMsg, setErrMsg] = useState('')

  const importMut = useMutation({
    mutationFn: (dryRun: boolean) =>
      api.importDevicesCSV({
        csv_text: csvText,
        default_room_id: defaultRoomId || undefined,
        dry_run: dryRun,
      }),
    onSuccess: (res) => {
      setErrMsg('')
      setResult(res)
      if (!res.dry_run && res.created > 0) {
        onImported(res.created)
      }
    },
    onError: (e: Error) => {
      setErrMsg(e.message || '导入请求失败')
    },
  })

  const handleFileChange = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    const reader = new FileReader()
    reader.onload = () => {
      setCsvText(typeof reader.result === 'string' ? reader.result : '')
      setResult(null)
      setErrMsg('')
    }
    reader.readAsText(file, 'utf-8')
    e.target.value = ''
  }

  return (
    <ModalShell
      title="批量导入设备资产（CSV）"
      subtitle={
        defaultRoomName
          ? `未填写 room_code 的行默认归属当前机房：${defaultRoomName}（支持中英文表头、U 位冲突预检与自动生成端口）`
          : '支持中英文表头、同机柜 U 位重叠预检与型号库端口自动生成'
      }
      maxWidthClass="max-w-3xl"
      onClose={onClose}
    >
      <div className="space-y-4 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2 dcim-subcard p-3">
          <div className="space-y-0.5">
            <div className="font-medium">步骤 1：准备 CSV 数据</div>
            <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
              下载标准模板填写，或直接上传 / 粘贴 CSV（单次最多 500 台设备）
            </div>
          </div>
          <div className="flex items-center gap-2">
            <a
              href={api.deviceImportTemplateUrl()}
              download
              className="sw-btn-ghost py-1.5 px-2.5 text-[11px]"
            >
              下载 CSV 模板
            </a>
            <label className="sw-btn-ghost py-1.5 px-2.5 text-[11px] cursor-pointer">
              选择 CSV 文件
              <input type="file" accept=".csv,text/csv,.txt" className="hidden" onChange={handleFileChange} />
            </label>
          </div>
        </div>

        <label className="block space-y-1.5">
          <span className="font-medium">CSV 内容</span>
          <textarea
            value={csvText}
            onChange={(e) => {
              setCsvText(e.target.value)
              setResult(null)
              setErrMsg('')
            }}
            rows={8}
            placeholder={SAMPLE_PLACEHOLDER}
            className="w-full dcim-card p-3 font-mono text-[11px] leading-relaxed"
            style={{ color: 'var(--text)' }}
          />
        </label>

        {errMsg && (
          <div className="dcim-subcard p-3 text-rose-400 border border-rose-500/30 font-mono text-[11px]">
            {errMsg}
          </div>
        )}

        {result && (
          <div className="dcim-subcard p-3 space-y-2.5">
            <div className="flex flex-wrap items-center gap-3 font-mono text-[11px]">
              <span className="font-semibold">
                {result.dry_run ? '预检结果（未入库）' : '正式导入结果'}
              </span>
              <span>总行数：{result.total}</span>
              <span className="text-emerald-400">
                {result.dry_run ? `通过校验：${result.valid}` : `成功入库：${result.created}`}
              </span>
              <span className={result.failed > 0 ? 'text-rose-400' : 'text-emerald-400'}>
                异常行数：{result.failed}
              </span>
            </div>

            {result.errors.length > 0 ? (
              <div className="max-h-40 overflow-y-auto space-y-1 border-t pt-2" style={{ borderColor: 'var(--border)' }}>
                {result.errors.map((err, idx) => (
                  <div key={`${err.line}-${idx}`} className="text-[11px] font-mono text-rose-400">
                    第 {err.line} 行{err.name ? ` (${err.name})` : ''}：{err.error}
                  </div>
                ))}
              </div>
            ) : (
              <div className="text-[11px] text-emerald-400">
                {result.dry_run
                  ? '全部记录通过型号、机房权限与机柜 U 位冲突校验，可放心执行正式导入。'
                  : `已完成 ${result.created} 台设备入库并自动初始化接口面板。`}
              </div>
            )}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-end gap-2 pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
          <button type="button" onClick={onClose} className="sw-btn-ghost py-1.5 px-3">
            关闭
          </button>
          <button
            type="button"
            disabled={!csvText.trim() || importMut.isPending}
            onClick={() => importMut.mutate(true)}
            className="sw-btn-ghost py-1.5 px-3"
          >
            {importMut.isPending ? '处理中…' : '预检校验'}
          </button>
          <button
            type="button"
            disabled={!csvText.trim() || importMut.isPending}
            onClick={() => importMut.mutate(false)}
            className="sw-btn py-1.5 px-3"
          >
            确认批量导入
          </button>
        </div>
      </div>
    </ModalShell>
  )
}
