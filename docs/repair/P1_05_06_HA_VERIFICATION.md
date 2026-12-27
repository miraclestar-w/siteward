# P1-05 / P1-06 HA 本步骤验收

基线：master / 18b92ca。当前工作区存在其他步骤及用户已有的大量修改，均保留；本步只补齐 HA 部署和验收，不实现 P1-07 之后的新内容。未提交或发布。

## 实现范围

- `deploy/docker-compose.yml`：复核已有 `single` profile 和 `ha_uploads` 挂载；裸启动只有 PG，单机 PG/API，HA 六服务无端口重复。API 直连端口收紧到回环地址，注明切换先停旧模式。
- `deploy/nginx.conf`：附件路径明确代理至两节点 API，关闭代理缓存，不公开原件目录，保留鉴权和范围检查。
- `deploy/docker-compose.ha-storage.yml`、`deploy/ha.env.example`：要求预置外部共享文件系统卷，缺配置失败；不把跨主机同名本地卷当作共享存储。
- `docs/guides/HA_STORAGE.md`、`README.md`：启动入口、裸启动变化、UID/GID 10001 权限、月报与附件存储位置、旧原件核对迁移/回退、跨主机边界、Nginx 重建后刷新 DNS、复验命令。
- `scripts/verify_ha_storage.mjs`：合成临时 env、随机项目名/回环端口、配置断言、真实单机及 HA 启动、报告共享、原件双向/LB读取、未登录/外部供应商拒绝、两节点强制重建及实际 mount 检查、夹具清理。未改后端业务逻辑。

## 真实命令与结果

1. `node --check scripts/verify_ha_storage.mjs`：通过，退出 0。
2. `COMPOSE_BIN=/Applications/OrbStack.app/Contents/MacOS/xbin/docker-compose node scripts/verify_ha_storage.mjs --config-only`：通过，退出 0；实际 Compose 渲染，不是手工 YAML 推演。
3. 同上去掉 `--config-only`：最终 Kettu 终端运行约 30 秒，命令结束，全部 PASS。使用当前 Dockerfile 构建候选，不使用远端应用 latest 替代。本机 Engine 29.8.2、独立 Compose 5.5.0，真实 PG16、NATS、VictoriaMetrics、Nginx 容器。
   - 单机 `/healthz`、`/readyz` 返回 200，再停单机保留卷并启动六服务 HA。
   - A/B/LB 均健康就绪；两个不同 node_id 可见；实际 `nginx -t` 通过。
   - A 归档月报，B/LB 查到同 ID 和 markdown；重建两节点后仍可读。
   - A 上传有效 PNG 返回 201，B/LB 下载 200，反向重复；长度、image/png、SHA-256 和逐字节完全一致。
   - 未登录返回 401，无归属供应商直连及 LB 返回 403。
   - 分别 force-recreate A/B，保留原卷并重启 LB；两件原 ID 在 A/B/LB 重读全部一致。
   - Docker inspect 确认共同项目内上传卷、仅上传目录挂载、API USER=siteward。
   - 最终夹具的容器、网络、卷和候选镜像由脚本限定项目清理。先前运行夹具的容器和卷亦已清理，曾构建的候选镜像缓存可能保留；没有清理用户资源。
4. `cd backend && go test -race -count=1 ./internal/api -run 'TestFiveRoleRBACMatrixAndAttachmentSniffing'`：通过，退出 0，1.582 秒。
5. `git diff --check`：通过，退出 0。

## 失败与修正记录

本机 `docker compose` 插件缺失；使用 OrbStack 自带独立 Compose。第一次实际构建因 Buildx 不可发现、BUILDPLATFORM 为空失败；随后临时插件配置未继承 Docker endpoint，连接 /var/run/docker.sock 失败，未创建容器。脚本现将 Buildx 和只读取得的 endpoint 放入临时 Docker 配置，不改用户设置。

一次中间验收在重启 LB 后沿用旧随机宿主端口，触发 readiness deadline exceeded；此前单机、双向附件、越权断言已通过，该次不计完整通过。脚本修正重启后重新查询端口，最终重新执行全部真实验收通过。

## 验证边界

真实运行使用随机隔离端口及关闭播种/仿真的合成覆盖，不直接运行默认端口 `make up-single/up-ha`，以免干扰当前服务；Makefile 已有对应 profile 命令，本步没有修改它。基础配置的 8081 唯一性已由真实 Compose 渲染检查。测试是同主机双容器，不证明跨主机 NFS/CephFS 或生产故障容灾。未接业务库、未迁移旧生产卷、未运行远程 CI。本步无后端代码修改，未重跑全包 Go/浏览器验证；后续“验证首批修复”应统合 P1-01 至 P1-06 的全量验收。
