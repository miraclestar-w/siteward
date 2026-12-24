# 标准设备清单库（DEVICE_CATALOG）

本仓库内置 **89 款标准基础设施 YAML 物模型（覆盖 28 个厂商、23 个设备分类与 5 种安装形态）**，完整定义位于 [`catalog/profiles/`](./catalog/profiles/)，涵盖 **Huawei、Cisco、H3C、Ruijie、Arista、Fortinet、Palo Alto、Hillstone、Sangfor、Dell、HPE、Lenovo、Inspur、Supermicro、Synology、APC、Vertiv、Santak、Eaton、Kehua、Ubiquiti、MikroTik、Hikvision、Dahua、Uniview、ZKTeco、ATEN** 以及 **通用无源/协议兜底模板（Generic）**，全部内置功率、风道、电源路数与承重（`weight_kg`）元数据。

> **关于设备面板图与生态导入**：
> 1. **零依赖动态 SVG 面板（已内置）**：前端 `DynamicFaceplateSVG` 根据端口布局、形态（标准机架 / 塔式 / 独立落地柜 / 吸顶壁挂 / 桌面）与无源配件类型自动生成高清矢量面板，同时支持自定义实拍图覆盖。
> 2. **海量真机模型一键导入**：系统内置 **[netbox-community/devicetype-library](https://github.com/netbox-community/devicetype-library)** YAML 转换导入器（管理端 `设备型号 -> 导入 YAML / NetBox` 或 `POST /api/v1/catalog/import-netbox`），粘贴开源 YAML 即可自动转换并入库使用。

> 下表为部分代表性型号的协议与硬件速查；完整 89 款型号可在应用内 **「设备型号中心（/catalog）」** 或 [`catalog/profiles/`](./catalog/profiles/) 目录中浏览与导出 YAML。

---

## 一、 网络、无线与光配线设备（交换机 / 防火墙 / AC / AP / ODF）

> **统一采集协议**：SNMPv2c/v3（标准 `IF-MIB` 64位流量 + `LLDP-MIB` 拓扑 + `ENTITY-MIB` 硬件）+ SNMP Trap（`linkUp/linkDown`）+ Syslog + SSH（Oxidized 配置备份与 Diff）。

| 厂商 | 标准型号 (`slug`) | 定位 | 高度 | 端口规格 | 核心性能指标 | 典型/最大功耗 | 厂商私有 Enterprise OID / 协议特点 | 面板图资源 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Huawei** | **CloudEngine S5735-L48T4X-A1**<br>`huawei-s5735-l48t4x-a1` | 千兆接入交换机 | 1U | 48×1G RJ45 + 4×10G SFP+ | 交换容量 176 Gbps（系统 432 Gbps）<br>包转发率 132 Mpps | 45W / 60W | `.1.3.6.1.4.1.2011.5.25.31` (hwEntityCpuUsage / Mem / Temp / Optical DOM)<br>Oxidized: `vrp` | [huawei-switch-48t4x.svg](./catalog/assets/huawei-switch-48t4x.svg) |
| **Huawei** | **CloudEngine S6730-H48X6C**<br>`huawei-s6730-h48x6c` | 万兆汇聚交换机 | 1U | 48×10G SFP+ + 6×40/100G QSFP28 | 交换容量 2.16~2.4 Tbps<br>包转发率 490 Mpps | 150W / 280W (双电源冗余) | Huawei VRP8 / `HUAWEI-ENTITY-EXTENT-MIB` + 光模块收发光功率 + 支持 gNMI | [huawei-switch-48x6c.svg](./catalog/assets/huawei-switch-48x6c.svg) |
| **Huawei** | **CloudEngine CE6865-48S8CQ-EI**<br>`huawei-ce6865-48s8cq-ei` | 数据中心 Leaf/核心（支持 CSS 堆叠） | 1U | 48×25G SFP28 + 8×100G QSFP28 | 交换容量 4.0~4.8 Tbps<br>包转发率 2,000 Mpps | 220W / 400W (1+1 冗余) | Huawei VRP8 / NETCONF / gNMI Telemetry + 完整 `HUAWEI-ENTITY-EXTENT-MIB` | [huawei-switch-48x6c.svg](./catalog/assets/huawei-switch-48x6c.svg) |
| **Huawei** | **HiSecEngine USG6555E**<br>`huawei-usg6555e` | 机房出口防火墙 | 1U | 8×GE 电口 + 2×GE Combo + 2×10G SFP+ | 防火墙吞吐 4~6 Gbps<br>最大并发连接 300 万 | 60W / 120W | Huawei SecMIB（并发会话数、IPS/AV、双机热备状态） | [firewall-ngfw.svg](./catalog/assets/firewall-ngfw.svg) |
| **Sangfor** | **NGAF-M1200**<br>`sangfor-ngaf-fw` | 下一代边界防火墙 | 1U | 6×GE 电口 + 2×10G SFP+ | 防火墙吞吐 8 Gbps<br>并发会话 200 万 | 70W / 110W | IPS / WAF / IPSec VPN / 双机 HA 监控（SNMP） | [firewall-ngfw.svg](./catalog/assets/firewall-ngfw.svg) |
| **Huawei** | **AC6508**<br>`huawei-ac6508-ac` | 机架无线控制器 (AC) | 1U | 10×GE + 2×10G SFP+ | 最大纳管 256 台 AP<br>转发能力 10 Gbps | 30W / 45W | CAPWAP / SNMPv3 / 主备 VRRP 状态 | [wireless-ac.svg](./catalog/assets/wireless-ac.svg) |
| **Huawei** | **AirEngine 5762-12**<br>`huawei-airengine-ap` | Wi-Fi 6 吸顶无线 AP | 0U | 1×2.5GE PoE+ | 双频并发 AX3000<br>最大 256 终端 | 12W / 15W | IEEE 802.3at PoE+ + CAPWAP 关联终端/信道监控 | [wifi-ap.svg](./catalog/assets/wifi-ap.svg) |
| **Generic** | **ODF-48LC**<br>`generic-odf-48lc` | 48 芯光纤配线架 (ODF) | 1U | 48 芯 LC/UPC 双工光纤耦合 | 插入损耗 <= 0.25 dB<br>单模 OS2 / 多模 OM3 | 0W（无源） | 主干光缆编号、熔接去向与纤芯使用台账 | [odf-panel.svg](./catalog/assets/odf-panel.svg) |
| **Cisco** | **Catalyst 9200L-48T-4X**<br>`cisco-c9200l-48t-4x` | 企业千兆接入 | 1U | 48×1G RJ45 + 4×10G SFP+ | 交换容量 176 Gbps（堆叠 256 Gbps）<br>包转发率 130.95 Mpps | 55W / 125W (`PWR-C5-125WAC`) | `.1.3.6.1.4.1.9.9` (`CISCO-PROCESS-MIB`, `CISCO-ENVMON-MIB`, `CISCO-ENTITY-SENSOR-MIB`)<br>Oxidized: `ios` | [cisco-switch-48t4x.svg](./catalog/assets/cisco-switch-48t4x.svg) |
| **Cisco** | **Catalyst 9300-48P**<br>`cisco-c9300-48p` | 企业 PoE+ 接入/汇聚 | 1U | 48×1G PoE+ + 模块化 4×10G/25G 上行 | 堆叠带宽 480 Gbps（StackWise-480）<br>全线速转发 | 715W AC (PoE 预算 437W, 双电源) | 同 Cisco IOS-XE + `POWER-ETHERNET-MIB`（单口 PoE 供电功率监测） | [cisco-switch-48t4x.svg](./catalog/assets/cisco-switch-48t4x.svg) |
| **Cisco** | **Nexus 93180YC-FX3**<br>`cisco-n9k-c93180yc-fx3` | 数据中心 Leaf/核心 | 1U | 48×10/25G SFP28 + 6×40/100G QSFP28 | 交换容量 3.6 Tbps<br>包转发率 1,200 Mpps | 375W / 600W (双 650W 冗余) | Cisco NX-OS MIB + gNMI / NX-API<br>Oxidized: `nxos` | [cisco-switch-48x6c.svg](./catalog/assets/cisco-switch-48x6c.svg) |
| **H3C** | **S5130S-52S-EI**<br>`h3c-s5130s-52s-ei` | 千兆接入（多厂商兼容代表） | 1U | 48×1G RJ45 + 4×10G SFP+ | 交换容量 176~336 Gbps<br>包转发率 132 Mpps | 45W / 65W | `.1.3.6.1.4.1.25506` (`HH3C-ENTITY-EXT-MIB`)<br>Oxidized: `comware` | [huawei-switch-48t4x.svg](./catalog/assets/huawei-switch-48t4x.svg) |
| **Generic** | **RFC Standard Switch**<br>`generic-rfc-switch` | **任意厂商兜底模板** | 1U | 动态通过 SNMP `ifTable` 自动发现 | 兼容所有支持 RFC 2863 交换机/路由器 | 按需配置 | 100% 标准 `IF-MIB` (64-bit) + `SNMPv2-MIB` + `LLDP-MIB`，零厂商依赖 | [cisco-switch-48t4x.svg](./catalog/assets/cisco-switch-48t4x.svg) |

---

## 二、 机架式服务器（Compute）

> **统一采集协议**：带外管理 **Redfish REST API / IPMI / SNMP**（电源、风扇、CPU 温度、RAID/磁盘健康）+ 业务侧 **SNMP / Categraf / Telegraf**（OS CPU/内存/网卡流量）。

| 厂商 | 标准型号 (`slug`) | 高度 | 典型硬件与扩展能力 | 供电规格 | 带外管理与采集协议 | 面板图资源 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Dell** | **PowerEdge R750**<br>`dell-poweredge-r750` | 2U | 双路 Intel Xeon，最多 24×2.5" NVMe/SAS 盘位，32 DIMM，板载双 10/25G OCP | 双冗余热插拔 PSU (800W~2400W 铂金/钛金) | **iDRAC9**（Redfish API + SNMP `.1.3.6.1.4.1.674.10892` + IPMI） | [server-2u.svg](./catalog/assets/server-2u.svg) |
| **Huawei** | **FusionServer 2288H V6**<br>`huawei-2288h-v6` | 2U | 双路 Xeon，12×3.5" 或 25×2.5" 盘位，32 DIMM，灵活网卡 | 双冗余热插拔 PSU (900W~2000W) | **iBMC**（Redfish API + SNMP `.1.3.6.1.4.1.2011.2.235` + IPMI） | [server-2u.svg](./catalog/assets/server-2u.svg) |
| **Generic** | **Redfish Standard Server**<br>`generic-redfish-server` | 2U | 通用 x86/ARM 机架服务器（兼容 HPE iLO / 浪潮 / 超微） | 双电源冗余 | 标准 **DMTF Redfish v1** (`/redfish/v1/Chassis/1/Thermal`, `/Power`) + `HOST-RESOURCES-MIB` | [server-2u.svg](./catalog/assets/server-2u.svg) |

---

## 三、 不间断电源（UPS 主机与外置电池扩展柜）

> **统一采集协议**：**SNMP (`UPS-MIB` RFC 1628 + 厂商私有 MIB)** / **Modbus TCP & RTU** + **SNMP Trap**（市电中断、电池低电量、旁路、过载）。平台将 **UPS 主机 (`ups`)** 与 **UPS 电池柜 (`ups_battery`)** 解耦建档，并在「供电路线图」中按直流母线配对呈现。

| 厂商 | 标准型号 (`slug`) | 高度 | 额定容量 / 电气规格 | 输入/输出特性 | 通信与协议支持 | 关键监控指标 | 面板图资源 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Huawei** | **UPS2000-G-10KRTL**<br>`huawei-ups2000-g-10krtl` | 3U | **10 kVA / 9 kW**（主机） | 在线式双变换，效率最高 95%，支持外接 72V 电池包 | **SNMP 卡** + **Modbus RS485 卡**；私有 OID `.1.3.6.1.4.1.2011.6.174` + RFC 1628 | 市电电压/频率、输出负载%、电池电量%、预计备电分钟、旁路告警 | [ups-rack.svg](./catalog/assets/ups-rack.svg) |
| **Huawei** | **ESS-72V-30Ah**<br>`huawei-ebm72v-battery` | 2U | **72V DC 电池扩展柜**（配对主机） | 支持热插拔串接扩容，直流空开保护 | 配对宿主 UPS 主机透传 SOH / 电压 / 续航估算 | 母线电压 (V)、健康度 SOH (%)、满载续航时长 (min) | [ups-battery.svg](./catalog/assets/ups-battery.svg) |
| **APC (Schneider)** | **Smart-UPS SRT 10kVA (SRT10KRMXLI)**<br>`apc-srt10krmxli` | 6U | **10 kVA / 10 kW**（主机） | 在线式双变换，含导轨，标配 LCD 状态屏 | **AP9631 Web/SNMP 卡** + `PowerNet-MIB` `.1.3.6.1.4.1.318.1.1.1` | 负载率、电池容量、后备时长、输入/输出电压、电池更换预警 | [ups-rack.svg](./catalog/assets/ups-rack.svg) |
| **APC (Schneider)** | **SRT192BP 电池包**<br>`apc-srt192bp-battery` | 3U | **192V DC 外置电池扩展柜** | 16 节 VRLA 免维护串联，支持多组级联 | 与 SRT 主机通过 Anderson 直流总线连接 | 母线电压 192V、健康度 SOH、备电续航时间 | [ups-battery.svg](./catalog/assets/ups-battery.svg) |
| **Vertiv (维谛)** | **Liebert GXT5-10KIRT5UXLE**<br>`vertiv-gxt5-10kirt5uxle` | 5U | **10 kVA / 10 kW** | 在线式双变换，效率最高 95% | **RDU101 SNMP 卡** + RFC 1628 | 负载%、输入/输出电压电流、电池健康与剩余备电时间 | [ups-rack.svg](./catalog/assets/ups-rack.svg) |
| **Generic** | **RFC1628 Standard UPS**<br>`generic-rfc1628-ups` | 3U | 按实际配置 | 标准单相/三相在线式 UPS | **RFC 1628 `UPS-MIB` (`.1.3.6.1.2.1.33`)** | 输入电压、输出负载、电池状态、剩余备电时间 | [ups-rack.svg](./catalog/assets/ups-rack.svg) |

---

## 四、 智能配电单元（Smart PDU）与标准机柜

| 厂商 | 标准型号 (`slug`) | 安装形态 | 电气规格与接口 | 核心能力与采集协议 | 面板图资源 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **APC (Schneider)** | **Rack PDU 2G Switched AP8953**<br>`apc-ap8953-pdu` | **0U 竖装**（机柜侧后部） | 200~230V / **32A / 7.4 kW**<br>24 口：**21×IEC C13 + 3×IEC C19** | **SNMP** 实时采集总电流/电压/功率/电能 (kWh) + 单口开关状态 + 扩展温湿度口 (`PowerNet-MIB` `.1.3.6.1.4.1.318.1.1.26`) | [pdu-0u.svg](./catalog/assets/pdu-0u.svg) |
| **通用标准** | **标准 42U 网络机柜 (600×1000)** | 落地立式 | 42U 有效空间，承重 1000kg，建议单柜功耗 ≤5kW | 2D 平面图与 2D 正反面 U 位图承载容器，支持 A/B 双路 PDU 绑定 | 前端动态 SVG 渲染 |
| **通用标准** | **高密 42U 服务器机柜 (800×1200)** | 落地立式 | 42U 有效空间，承重 1500kg，前后高通风率网孔门，单柜功耗 8~15kW | 同上，支持冷热通道与前后温湿度探头绑定 | 前端动态 SVG 渲染 |

---

## 五、 动环传感器与边缘采集网关（温湿度 / 水浸 / 门磁 / 烟感）

> **统一采集架构**：传感器走 **RS485 (Modbus RTU)** 菊花链（最长 1200m，默认 `9600-8-N-1`）接到机房内的 **RS485 转以太网/MQTT 边缘网关**，由 Telegraf 轮询 Modbus TCP 或订阅 MQTT Topic 实现**毫秒级告警上报**。

| 类别 | 行业标准参考型号 (`slug`) | 测量性能 / 量程精度 | 通信协议与标准寄存器 / Topic 约定 | 告警触发方式 | 图标/外观资源 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **温湿度传感器** | **工业 RS485 温湿度变送器 (参考 RS-WS-N01-2)**<br>`generic-modbus-temp-humi` | 温度：`-40~80°C`（精度 `±0.5°C`）<br>湿度：`0~100%RH`（精度 `±3%RH`） | **Modbus RTU/TCP**（功能码 `03`）：<br>`0x0000` 湿度 (`uint16 / 10`)<br>`0x0001` 温度 (`int16 / 10`)<br>（不同厂商可在 Profile 中自由配置地址与缩放因子）<br>同时支持 **MQTT** JSON 上报 | 周期轮询 (15~30s) + 越界告警（推荐机房阈值：温度 >27°C 警告 / >32°C 严重；湿度 <30% 或 >70% 警告） | [sensor-temp-humi.svg](./catalog/assets/sensor-temp-humi.svg) |
| **非定位式水浸** | **RS485 水浸控制器 + 漏水感应绳 (参考 RS-SJ-N01)**<br>`generic-modbus-water-leak` | 响应时间 `<1s`，支持最长 100m 漏水感应绳，支持绳断线检测 | **Modbus RTU/TCP**（功能码 `02/03`）：<br>`0x0000` 漏水状态（`0=正常, 1=漏水`）<br>`0x0001` 感应绳故障（`0=正常, 1=断线`）<br>同时支持干接点接入 IO 模块 + **MQTT** 变化即推 | **事件驱动（被动秒级推送）+ 5s 高频保底轮询**，一旦触发立即产生 `critical` 事件并在机房平面图红光闪烁定位 | [sensor-water-leak.svg](./catalog/assets/sensor-water-leak.svg) |
| **定位式水浸** | **定位式漏水检测控制器 (参考 TraceTek / 祥为)**<br>`generic-modbus-water-leak-locating` | 定位精度 `±0.5m ~ ±1m`，支持 150m~500m 定位感应线 | **Modbus TCP/RTU**：<br>状态寄存器 + 漏水距离寄存器（`uint16 / 10` 米） | 除触发 `critical` 告警外，在平面图上直接高亮对应防区的具体泄漏米数位置 | [sensor-water-leak.svg](./catalog/assets/sensor-water-leak.svg) |
| **门磁 / 烟感 IO 模块** | **工业以太网 IO 采集模块 (参考 USR-IO424T / ADAM-6050)**<br>`generic-io-module` | 4~12 路数字量干接点输入 (DI) + 继电器输出 (DO) | **Modbus TCP** + **MQTT 主动变化上报**（DI 电平翻转立即推送） | 烟感报警 (`critical`)、机房门非法开启 (`warning`) | [sensor-water-leak.svg](./catalog/assets/sensor-water-leak.svg) |
| **边缘串口网关** | **4口/8口 RS485 转以太网/MQTT 网关 (参考 USR-N540)**<br>`generic-rs485-gateway` | 4/8 路隔离 RS485 串口，支持 Modbus RTU 自动转 Modbus TCP / MQTT | 作为机房内所有 Modbus 传感器的汇聚接入点，配合机房内的 Telegraf 边缘代理工作 | 网关离线时抑制下挂传感器告警风暴（告警收敛） | — |

---

## 六、 门禁控制与视频监控（Access Control / Camera / NVR）

| 厂商 | 标准型号 (`slug`) | 类别 | 安装规格 | 核心能力与接口 | 协议与监控指标 | 面板图资源 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Hikvision** | **DS-K2604T 四门联网门禁主机**<br>`hikvision-ds-k2604t-access` | `access_control` | 1U 机柜式 | 4×双向门控 (Wiegand/RS485) + 消防联动 + RJ45 | Modbus TCP / ISAPI / SNMP，门磁状态、强行闯入告警 | [access-controller.svg](./catalog/assets/access-controller.svg) |
| **Dahua** | **ASC1204C-S 壁挂门禁控制器**<br>`dahua-asc1204c-access` | `access_control` | 0U 入口墙装 | 4×门控通道 + 10万持卡权限 / 15万事件日志 | HTTP / Modbus TCP，管控区域、实时锁闭态、留存周期 | [access-controller.svg](./catalog/assets/access-controller.svg) |
| **Hikvision** | **DS-2CD3T46WDV3 4MP 摄像机**<br>`hikvision-ds-2cd3t46-camera` | `camera` | 0U 吸顶/壁装 | 4MP 2560×1440 H.265+、EXIR 30m、PoE | ONVIF / RTSP / SNMP，视频流在线与录像状态 | [cctv-camera.svg](./catalog/assets/cctv-camera.svg) |
| **Hikvision** | **DS-7732NXI-I4/16P 32路 NVR**<br>`hikvision-ds-7732nxi-nvr` | `nvr` | 2U 机柜式 | 32路接入、内置 16×PoE+ 端口、4盘位 RAID5 + 10G SFP+ | SNMP / HTTP，磁盘阵列健康、在线通道数、录像留存天数 | [nvr-2u.svg](./catalog/assets/nvr-2u.svg) |

---

## 七、 已沉淀的机器可读物模型清单（共 30 份 YAML）

在 [`catalog/profiles/`](./catalog/profiles/) 目录中已预置可直接被后端加载的 30 份标准 YAML 物模型（涵盖型号级精准驱动 + 通用标准协议 Tier-3 兜底）：

* **网络、无线与配线**：`huawei-s5735-l48t4x-a1`、`huawei-s6730-h48x6c`、`huawei-ce6865-48s8cq-ei`、`huawei-usg6555e`、`sangfor-ngaf-fw`、`huawei-ac6508-ac`、`huawei-airengine-ap`、`generic-odf-48lc`、`cisco-c9200l-48t-4x`、`cisco-c9300-48p`、`cisco-n9k-c93180yc-fx3`、`h3c-s5130s-52s-ei`、`generic-rfc-switch`（RFC 2863 兜底）
* **服务器**：`dell-poweredge-r750`、`huawei-2288h-v6`、`generic-redfish-server`（DMTF Redfish 兜底）
* **UPS 主机、电池扩展柜与 PDU**：`huawei-ups2000-g-10krtl`、`huawei-ebm72v-battery`、`apc-srt10krmxli`、`apc-srt192bp-battery`、`vertiv-gxt5-10kirt5uxle`、`generic-rfc1628-ups`（RFC 1628 兜底）、`apc-ap8953-pdu`
* **门禁与视频监控**：`hikvision-ds-k2604t-access`、`dahua-asc1204c-access`、`hikvision-ds-2cd3t46-camera`、`hikvision-ds-7732nxi-nvr`
* **动环与 IO**：`generic-modbus-temp-humi`、`generic-modbus-water-leak`、`generic-io-module`
