# 生产部署记录

2026-12-22 首次发布 [TicTick Hi](https://hi.tictick.com)，应用版本为 `170f1304`。数据库为新建的 PostgreSQL 16，已执行至 `0056_session_activity.sql`。没有迁入本地演示数据。

同日上线双重验证。升级前生成逻辑备份并校验，执行 `0057_operator_mfa.sql` 后仅更新 `api`（含前端）至 `606ba8d2`。`sync`、`backtest` 和 `notify` 仍运行 `170f1304`。公网就绪检查通过，登录页和会话页资源与发布包一致，未登录请求 `/api/auth/mfa` 返回 401。

账号默认保持原登录方式。在[登录会话](https://hi.tictick.com/system/sessions)选择“绑定验证器”，确认当前密码后扫描二维码，保存仅展示一次的 8 个恢复码。10 分钟内提交 6 位动态码，验证成功才启用，并撤销其他会话。

2026-12-31 发布 K 线可视窗口高低价标注，`api` 镜像为 `tictick-hi:bc6352b6`。已校验前端文件，后端程序与 `606ba8d2` 的 SHA-256 一致，数据库仍为 0057。升级前的 `backups/pre-prices-20261231T021455Z.dump` 通过校验和与完整读取检查。仅重建 API，其他服务和 Caddy 未重启。公网健康检查及概览、研究、回测详情、交易详情的页面资源比对通过。需要回退时将 `HI_VERSION` 改回 `606ba8d2` 并仅重建 `api`，无需还原数据库。

## 运行方式

- 服务器的 `~/tictick-hi/compose.yaml` 管理独立 Docker Compose 项目 `tictick-hi`。常驻服务为 `postgres`、`api`、`sync`、`backtest` 和 `notify`。一次性 `migrate` 成功后退出。未部署 `trading`，反向代理拒绝交易和交易所账号写入。
- 复用已有 Docker Caddy，自动管理 HTTPS。仅 API 接入共享代理网络，使用上游 `tictick-hi-web:8080`。API 与数据库均未发布宿主机端口。Caddy 宿主机挂载文件由共享代理项目管理。更新代理时保留其他站点，先备份、校验，再热加载。仅合入当前站点片段 `releases/170f1304/site.caddy`，不要用历史整份配置覆盖其他站点。
- 数据卷为 `tictick-hi_pgdata`。服务器 `private/app.env`、`private/postgres.env` 分别存放应用连接及加密密钥、数据库管理凭证。文件权限为 0600。初始管理员用一次性容器创建，常驻服务无需初始密码。恢复数据库时须保留对应的加密密钥。

## 生产磁盘与目录

2026-12-22 核验 100 GB 数据盘 `/dev/vdb` 挂载在 `/data`。服务器上的访问路径保持不变。Compose 文件与 `private/` 配置仍在系统盘。

| 原访问路径 | 数据盘目录 | 用途 |
| --- | --- | --- |
| `/var/lib/docker` | `/data/docker` | Docker 数据，包含 PostgreSQL 卷 `tictick-hi_pgdata` |
| `/var/lib/containerd` | `/data/containerd` | 容器镜像与快照 |
| `~/tictick-hi/backups` | `/data/tictick-hi/backups` | 数据库备份、校验文件和代理配置备份 |
| `~/tictick-hi/releases` | `/data/tictick-hi/releases` | 发布包与构建目录 |

备份和发布目录通过 systemd 绑定挂载，依赖 `data.mount`，均已启用开机挂载。重启后或发布前，在部署账号下执行以下检查。若任一检查失败，先修复挂载再写入文件。

```sh
(
  set -eu
  cd ~/tictick-hi
  mountpoint -q /data
  for dir in backups releases; do
    mountpoint -q "$dir"
    test "$dir" -ef "/data/tictick-hi/$dir"
    findmnt -T "$dir" -o SOURCE,TARGET,FSTYPE
  done
  df -h / /data
)
```

## 发布与回退

GitHub Actions 检查代码。生产发布为手动操作。用通过检查的提交构建 Linux amd64 静态程序及前端，排除源码映射、本机凭据和数据。核验发布包校验和，在 `releases/<版本>/image` 构建带版本号的非 root 运行镜像。保留上一版镜像和配置。

升级前先备份，检查迁移对旧版的兼容性，更新服务器 `.env` 中的 `HI_VERSION`。在服务器部署目录执行下列命令，确认迁移成功后再更新应用容器。

```sh
sudo docker compose -p tictick-hi -f compose.yaml config -q
sudo docker compose -p tictick-hi -f compose.yaml run --rm --no-deps migrate
sudo docker compose -p tictick-hi -f compose.yaml up -d --no-deps --wait api sync backtest notify
sudo docker compose -p tictick-hi -f compose.yaml ps -a
curl -fsS https://hi.tictick.com/readyz
```

核对登录、概览、退出后鉴权失效和其他共享站点。工作进程状态以 Docker 实例与任务心跳共同判断，空队列在页面上也可能显示正常。

回退时先检查数据库和登录方式是否兼容。已有账号启用双重验证后，禁止将 API 回退到不校验动态码的旧版，恢复时必须保留对应的 `ENCRYPTION_KEY`。若数据库兼容，回退版本号并重新创建相应应用容器。若不兼容，先将对应备份恢复至独立数据库并验证，再安排切换。禁止执行 `down -v`。

首次部署已在一次性隔离 PostgreSQL 容器完成首份逻辑备份的恢复验证。目录迁移后，首份备份和双重验证升级前的备份均从原路径通过 SHA-256 校验与 `pg_restore -f /dev/null` 完整读取检查。数据库与这些备份位于同一块磁盘，磁盘故障可能使两者同时丢失，目前未配置定时异地备份。更多维护步骤见 [生产运行手册](production-runbook.md)。
