import type { ChecklistItemSpec, ChecklistTemplate } from '../../api/types'

export type ChecklistDraft = Pick<ChecklistTemplate, 'code' | 'name' | 'category' | 'description' | 'items'> &
  Partial<Pick<ChecklistTemplate, 'id' | 'version'>>

interface Preset {
  label: string
  code: string
  name: string
  category: 'network' | 'comprehensive' | 'power'
  description: string
  items: Array<[title: string, target: string, method: string, criteria: string, unit?: string, photo?: boolean]>
}

export const acceptanceDrafts: Preset[] = [
  {
    label: '双专线切换',
    code: 'NET-HA',
    name: '双专线切换与业务连续性验收',
    category: 'network',
    description: '每组主备线路建一单。记录批准的窗口、业务范围、变更单、见证人与回退条件。复测须关联原失败项。',
    items: [
      ['核实物理路径', '主备线路及交接点', '逐段对照竣工图与现场，拍摄线路标识。注明共享设施和未知段。', '满足【待填 路径独立要求及依据】，所有共用点有风险结论。', '', true],
      ['核对正常基线', '测试工位与业务端', '记录线路编号、时间、对时误差、探测间隔、超时、观察窗口及日志编号。', '丢包、时延和业务登录符合【待填 基线及采样口径】。'],
      ['主线不可用时的切换', '备用路径与存量会话', '核对批准演练的设备事件、逐次探测和测试通话记录，分别记录连续丢包与掉线数。', '实际承载路径正确，满足【待填 连续丢包和原会话中断上限】。'],
      ['新交易恢复', '业务端测试交易', '记录事件时间、首次稳定成功时间和连续成功次数，附脱敏业务日志编号。', '按【待填 稳定成功定义与恢复时限】验证，时间分辨率足够。', '秒'],
      ['线路劣化与回切', '主备出口与业务端', '分别记录质量劣化和恢复回切时的路径、会话影响、观察时间与最终状态。', '两种场景均符合【待填 回切与稳定性要求】，业务方确认恢复。'],
    ],
  },
  {
    label: '终端与应用',
    code: 'ENDPOINT',
    name: '终端外设与应用策略验收',
    category: 'comprehensive',
    description: '按岗位和区域分别抽验。使用经批准的测试终端，附脱敏清单与审计材料编号，区分管理平台覆盖和现场抽样。',
    items: [
      ['核对策略覆盖', '岗位与应管终端', '核对策略版本、应管数、已生效数、离线及未上报数，附脱敏差异清单。', '符合【待填 岗位、批准策略版本及覆盖要求】，每个例外均有依据。', '台'],
      ['USB 外设管控', '测试终端的外设策略', '依据批准清单，核对业务耳机、存储外设的允许与阻断结果及对应审计记录。', '允许与禁止场景都符合岗位策略，必要外设可正常使用。'],
      ['应用和网络访问', '业务应用与授权网络', '记录抽样终端编号、允许和禁止场景的验证结果，关联策略导出与审计记录。', '满足【待填 抽样范围及应用和网络访问清单版本】，实际生效与策略一致。'],
      ['例外与复核', '未生效终端和临时授权', '核对工单、责任人、到期时间、复查结论及权限回收记录。', '无未获批准或过期的例外，复核人能按记录追溯。'],
    ],
  },
  {
    label: 'UPS 保障',
    code: 'UPS-LOAD',
    name: 'UPS 带载与工位保障验收',
    category: 'power',
    description: '按供电范围建单。仅核验授权人员按批准方案执行的测试记录，保留审批单、窗口、中止条件、回退与恢复确认。',
    items: [
      ['核实保障范围', 'UPS、配电回路与工位', '对照配电图和台账，拍摄回路标识，核对 A/B 路共同上游及保障工位。', '覆盖【待填 区域及保障工位清单】，共用单点已评估。', '工位', true],
      ['核对负载能力', 'UPS 主机与关键负载', '分别记录额定和实测有功功率 kW、视在功率 kVA，按相同单位核对容量。', '有功与视在负载均满足【待填 工况及容量余量要求】。'],
      ['核验实测续航', '电池组和实际保障区域', '记录指定负载、起止时间、温度、告警及测试报告编号。另列电量与面板预估续航。', '带载实测达到【待填 约定负载和目标分钟数】，仅有预估不能判通过。', '分钟'],
      ['恢复与复核', '供电回路和关键业务', '核实恢复后的供电状态、设备告警、业务见证结果和异常复测记录。', '供电与业务恢复均有记录，复核人确认无未处理的关键异常。'],
    ],
  },
]

export function buildAcceptanceDraft(preset: Preset, existing: Pick<ChecklistTemplate, 'code'>[]): ChecklistDraft {
  const codes = new Set(existing.map((item) => item.code))
  let number = 1
  while (codes.has(preset.code + '-' + number)) number++
  const { name, category, description } = preset
  return {
    code: preset.code + '-' + number, name, category, description,
    items: preset.items.map(([title, target, method, pass_criteria, metric_unit, photo], index) => ({
      key: preset.code + '-' + String(index + 1).padStart(2, '0'),
      category, title, target, method, pass_criteria, metric_unit,
      require_photo: Boolean(photo), require_criteria: true,
    })),
  }
}

export function missingCriteria(item: ChecklistItemSpec): boolean {
  return item.pass_criteria.includes('【待填') || (item.require_criteria === true && !item.pass_criteria.trim())
}

export function usableTemplate(template: ChecklistTemplate): boolean {
  return template.status === 'approved' && template.items?.length > 0 && !template.items.some(missingCriteria)
}

// A specialist standard may share the comprehensive category. It must be
// explicitly selected, never silently assigned by a quick inspection action.
export function routineTemplateId(templates?: ChecklistTemplate[] | null): string {
  const routine = (templates ?? []).filter(t => usableTemplate(t) && !t.items.some(item => item.require_criteria))
  return routine.find(t => t.category === 'comprehensive')?.id ?? routine[0]?.id ?? ''
}
