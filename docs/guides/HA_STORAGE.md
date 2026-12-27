# HA 启动与附件持久化（P1-05、P1-06）

`deploy/docker-compose.yml` 是开发编排。生产须使用独立生产库、强密钥及关闭 Demo 播种；不要把开发默认值用于生产。

## 启动选择

从仓库根目录执行 `make up-single`，只启动 PostgreSQL 和单机 API；执行 `make up-ha`，启动 PostgreSQL、VictoriaMetrics、NATS、两 API 节点和 Nginx。裸 Compose 启动只启动 PostgreSQL，`make up-pg`、`make up-infra` 行为保留。

两种模式互换时先执行 `make down`（不加 `-v`），再启动目标模式。profile 不会自动停止此前模式的容器。两种模式都使用 8081，因此不能同时运行。A、B 的直连 API 默认绑定回环 8081、8082；LB 为 8080。不要同时启动占用相同端口的生产 Web。

## 存储边界与最小权限

同主机双容器使用项目内 `ha_uploads` 命名卷，两个节点均挂载到 `/app/data/uploads` 并设置相同 `UPLOAD_DIR`。只共享附件目录，不共享节点 TSDB 或整个 `/app/data`。容器按 UID/GID 10001 运行，新卷从镜像目录继承所有权；已有卷必须先核对权限。不要通过 root 运行 API 或 chmod 777 解决权限问题。

月报快照存于共同 PostgreSQL 中，报告即时导出；附件数据库仅存相对文件名和元数据，原件存于共享目录。数据库备份不能代替原件备份。Nginx 代理附件请求到 API，保留身份与范围检查、禁用代理缓存；不得公开 alias 该目录。节点重建导致 IP 变化时，Nginx 1.27 需重启或 reload 重新解析上游。

## 跨主机

同名本地卷不是跨主机共享。预先在每台 Docker 主机创建指向同一 NFS/CephFS 导出的卷，限定可访问的节点网段、UID/GID 10001、目录 0750；验证每节点写入、另一节点读取及 fsync 持久性。先核对服务器持久化、备份与故障策略，再切流。覆盖配置不自动创建或认领存储。

复制 `deploy/ha.env.example` 到单独配置文件，填入预置卷名。与本机基础编排合并的存储示例：

```sh
docker compose --env-file /path/to/ha.env -f deploy/docker-compose.yml -f deploy/docker-compose.ha-storage.yml --profile ha config --quiet
```

此覆盖只声明外部存储。跨主机的数据库、节点地址、互检网络和 LB 路由仍须部署人员明确配置；本仓库开发编排的服务 DNS 仅适合同一 Compose 网络，不是跨主机完整部署方案。缺外部卷时启动必须失败，不回退到本地卷。

## 旧原件迁移与回退

1. 暂停上传及写入，分别备份数据库和每个旧节点上传目录；保留节点与卷，不删除。
2. 按数据库 `storage_path` 汇集原件，对每件核对文件名、长度、SHA-256。同名异内容、元数据缺原件或无法归属时停止切流，人工确认后再处理。不要覆盖冲突文件。
3. 复制到共享目录，按 UID/GID 10001 验证读写；两节点直连和 LB 用原 ID 下载并校验。重建两个 API 节点保留卷后再次核对。
4. 失败时停新节点，恢复原配置、数据库快照和旧目录，核对一致性后恢复写入。跨主机存储故障不能靠只切换 API 节点解决。

## 合成夹具复验

```sh
node scripts/verify_ha_storage.mjs --config-only
node scripts/verify_ha_storage.mjs
```

插件缺失但有独立 Compose 时，设置 `COMPOSE_BIN=/absolute/path/to/docker-compose`。脚本不读取仓库 `.env`，以随机项目名、随机回环宿主端口及临时合成配置构建当前 Dockerfile；先验证单机就绪，再保留卷切换 HA，验证 A→B、B→A、LB 的 PNG 原件长度、MIME、SHA-256 和字节；逐一强制重建 A/B 后按原 ID 再读，检查实际 mount，最后仅清理本次创建的项目及卷。没有 Docker/PG 时只能运行配置测试，不能宣称真实启动通过。

这验证同主机 Compose。跨主机 NFS/CephFS、生产卷迁移与真实业务范围授权需在对应部署环境单独验收。
