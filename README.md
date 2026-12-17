# CloudShare 1.1

Go / Gin、SQLite WAL、Vue 3、Tailwind CSS。单实例部署，数据默认保存在工作目录。运行时无需 Docker、Node、Redis 或独立数据库。访客入口为 /，管理入口为 /admin，分享入口为 /s/分享码。

## Linux amd64 安装

适用于使用 systemd 的 Linux。先将安装包上传到服务器并在 /opt/cloudshare 之外解压。Debian 或 Ubuntu 示例

```bash
sudo apt-get update
sudo apt-get install -y sqlite3 curl ca-certificates util-linux tar
mkdir cloudshare-install && cd cloudshare-install
tar xzf ../cloudshare-linux-amd64.tar.gz
sudo bash install.sh
sudo systemctl status cloudshare
curl -fsS http://127.0.0.1:8080/api/public
```

保存终端显示的随机管理员密码。安装脚本创建 cloudshare 运行账户、独立的 cloudbuild 构建账户和 /opt/cloudshare。sqlite3 命令行用于备份恢复。若从源码运行安装脚本，还需事先安装 Go 1.26.5 和 Node 24，并建议先用普通账户执行下方构建命令。

默认只监听回环地址。可通过 SSH 本地转发访问，或将 nginx.conf 或 Caddyfile 示例中的域名、证书改为自己的，配置 HTTPS，设置 /opt/cloudshare/config.yaml 中 proxy 为 true 后执行 sudo systemctl restart cloudshare。仅信任本机反向代理。勿将项目、数据库或文件目录作为 Web 根目录。浏览器复制和登录请使用 HTTPS 或 localhost。前置 CDN 时需要额外校验客户端真实 IP。

## 管理文件

- 文件管理支持拖放、批量上传，先分块计算 SHA-256，随后每片 4 MiB 上传。中断后在同一目录重新选择原文件，新版本从原文件入口再次选择。未完成的分片闲置 24 小时后清理。
- 点文件名或更多打开详情。编辑可重命名、指定逻辑文件夹、分类、HTTPS 封面地址、权重、推荐和公开状态。文件夹和分类随文件生成，不提供独立空目录。外部封面应使用可信图床。预览限管理员，支持常见图片、文本和 PDF。
- 文件默认私有。**公开会展示该文件所有保留版本及更新说明**，允许公开下载时也能下载旧版本。只想分享当前版本请使用分享链接。文件详情可上传新版本、切换和删除旧版本。新增版本后按写入顺序保留最近 versions 个版本，默认 5。无引用对象标记后延迟 8 天回收。
- 勾选多个文件创建批量分享，访客逐个下载。分享管理可复制链接、显示二维码、禁用、恢复和删除。免密单文件可使用 /api/direct/分享码，自动跳转到签名链接。密码分享通过页面验证。取消公开不影响独立分享，需要同时撤销分享。
- 下载令牌 15 分钟内可发起请求，已开始的传输不因令牌到期中断。单令牌串行处理单段 Range。同令牌按区间并集计完整下载，重叠字节按实际写出累加。新令牌是新的下载，断点工具需保留最终签名 URL。总次数、每日次数按首次开始扣减，失败不退。流量统计是应用向 HTTP 连接成功写出的字节，无法证明客户端已保存。预览及管理下载也计入站点统计。日期按服务端本地时区和首次请求归属。
- Go 流式下载并限制传输速度，反向代理禁用缓冲。当前未使用 X-Accel-Redirect，便于按请求计量和并发控制。进程异常退出时进行中的传输可能少计。单分享速度为每路 KB/s，分享及站点流量按 MiB 累计。限额为 0 表示不限。
- 配置文件支持 uploads、downloads、per_ip、per_share、requests_per_minute、reserve_mb、site_mb、versions、sync_minutes 等，修改后重启。单 IP 每分钟超过请求限制封禁 2 分钟，窗口内连续累计 5 次密码错误封禁 15 分钟。并发和封禁在进程内维护。全站流量为历史累计，不按月重置。
- 更换 storage 时先停止服务，迁移原 objects 和 temp，确认运行账户有读写权限，再修改配置并启动。请勿使用网络共享挂载保存 SQLite。日志使用 journald 的轮转与容量策略，可用 journalctl -u cloudshare 查看。

## GitHub 文件订阅

在 GitHub 订阅添加 owner/repo 或 HTTPS 仓库地址。默认选最新 Release 第一个附件，也可指定完整附件名或 Release Tag。如需分支文件，请同时填写分支与文件路径，例如 main 和 dist/app.zip。支持 GitHub API 返回的原始文件，受上游大小和频率限制。Release 必须有附件。需要凭证时在系统设置填写 GitHub Token，建议仅授予目标仓库内容读取权限。Token 使用 data/key 加密保存。仅支持 github.com，下载只接受指定 GitHub HTTPS 域名，重定向剥离认证头。

首次添加会排队执行，之后默认每 30 分钟检查一次，支持手动同步。相同内容不重复新增版本。自动公开在写入新版本时生效。关闭自动公开不会撤销现有公开状态，已有公开文件的后续版本仍可见。如需转为私有，请同时修改文件权限。取消订阅保留文件。

## GitHub 热更新

**这是从指定仓库拉取、测试、构建再重启的升级，切换期间会短暂中断。** 仅配置自己信任且有分支保护的仓库，仓库代码和构建依赖会在服务器运行。GitHub 文件订阅及其 Token 与系统升级相互独立。

1. 将源码（含 go.sum、package-lock.json、001.sql、测试和前端源码）推送至自己的 GitHub 仓库。不要推送 data、storage、config.yaml、任何密钥或备份。默认使用公开仓库。私有仓库需为 cloudbuild 单独配置只读 Git 凭据。
2. 服务器安装 git、Go 1.26.5、Node 24 和 npm，确保 systemd 环境中的 cloudbuild 能运行 go、git、node、npm。建议小内存 VPS 配置 swap 并预留构建磁盘空间。首次构建需要联网下载依赖。
3. root 编辑 /etc/cloudshare-update，保持仅 root 可写。填写 REPO=https://github.com/你的账号/你的仓库.git 和 BRANCH=main。如修改监听地址，请同时调整 HEALTH。
4. 在 /opt/cloudshare/config.yaml 设置 updates 为 true，执行

```bash
sudo systemctl enable --now cloudshare-update.path
sudo systemctl restart cloudshare
```

5. 系统设置中点击「检查并更新」，输入当前管理员密码。后台每 8 秒刷新状态。也可执行 sudo systemctl start cloudshare-update.service。日志见 sudo journalctl -u cloudshare-update.service。

构建使用独立账户，单并发执行 Go 测试与编译。没有新提交时跳过。构建成功再停止服务、备份 SQLite、更换程序与 web，启动后检查公共 API。若启动或健康检查失败，脚本尝试恢复原程序、静态资源和数据库。更新保留配置、存储和密钥。首次更新没有本地 revision，会执行一次完整构建。重大迁移前另做完整备份。脚本不自动替换 root 管理的部署脚本、服务文件或配置，断电、磁盘写满和不兼容的数据迁移需人工恢复。建议在低峰操作，服务关闭最多等待进行中的 HTTP 请求 45 秒。

## 备份与恢复

每日自动生成 SQLite 快照，普通快照保留最近 7 份。后台可手动备份。升级前和恢复前的特殊快照单独保留，需定期清理。数据库快照不含实体文件，**必须同时保护 data/key 和 storage/objects**。推荐定期完整备份到另一块磁盘，并加密异地保存。

```bash
sudo /opt/cloudshare/backup.sh /var/backups/cloudshare-$(date +%s).tar.gz
sudo /opt/cloudshare/restore.sh /opt/cloudshare/data/backups/实际文件名.db
```

若自定义 storage，在两个命令最后追加存储目录绝对路径。restore.sh 只恢复数据库，恢复前校验数据库完整性和实体存在性。备份压缩包应与存储目录分离。使用完整压缩包恢复时，在已安装的主机先核对配置与版本。下例使用默认路径，在 root 下执行，先为旧实例保存独立备份。

```bash
set -e
cd /opt/cloudshare
stage=$(mktemp -d)
tar xzf /var/backups/你的完整备份.tar.gz -C "$stage"
sqlite3 "$stage/data/cloudshare.db" 'pragma integrity_check'
# 确认结果为 ok，检查备份内配置、端口与存储位置
systemctl stop cloudshare
cp -a "$stage/objects/." storage/objects/
chown -R cloudshare:cloudshare storage/objects
install -m 600 -o cloudshare -g cloudshare "$stage/data/key" data/key
install -m 640 -g cloudshare "$stage/config.yaml" config.yaml
install -m 600 -o cloudshare -g cloudshare "$stage/data/cloudshare.db" data/backups/import.db
./restore.sh /opt/cloudshare/data/backups/import.db
```

恢复完成后确认登录、下载和订阅，再清理临时解压目录。重置管理员密码可在停服后于安装目录执行以下命令。

```bash
read -rs ADMIN_PASSWORD
export ADMIN_PASSWORD
sudo --preserve-env=ADMIN_PASSWORD -u cloudshare env RESET_ADMIN=1 ./cloudshare init
unset ADMIN_PASSWORD
sudo systemctl start cloudshare
```

卸载使用 sudo /opt/cloudshare/uninstall.sh，保留原数据库、对象、账户及配置。请先确认没有升级进行中。

## 本地开发与测试

```bash
npm ci
npm run build
go test ./...
go vet ./...
go build -o cloudshare .
read -rs ADMIN_PASSWORD
export ADMIN_PASSWORD
./cloudshare
```

首次密码使用 12 至 72 字节。Windows 下生成 cloudshare.exe，通过 PowerShell 环境变量 ADMIN_PASSWORD 初始化。浏览器冒烟测试使用 npm run smoke，Windows 使用 Edge，Linux 需先安装 Playwright Chromium。测试在独立临时目录启动 127.0.0.1:18837。Go 测试使用临时 SQLite 和模拟 GitHub HTTP 响应。真实仓库网络、systemd 升级回滚及 2 核 2 GB 压测需在目标环境验证。

当前针对个人规模设计，文件与版本元数据一次加载，SQLite 单连接，部分管理操作串行。大量文件、高并发或长期运行时需监测数据库、备份目录、构建缓存和磁盘余量。
## 访客上传与审核

下载中心的「上传文件」允许匿名提交单个非空文件，最大 50 MiB。提交时会立即上传，不支持断点续传。每个 IP 同时只能有一个访客上传，每分钟最多尝试 10 次。反向代理需要允许 50 MiB 的请求体，并正确传递真实客户端 IP。

后台「上传审核」展示待审文件及用量。5 GiB 为待审文件与在途上传共用的逻辑上限，按每次提交的原始大小预留，不预先占用磁盘。待审文件没有公开下载地址。管理员可以下载检查，请勿直接运行来源不明的文件。通过后文件移入「文件管理」下的「访客上传」文件夹，默认私有。需要公开时再编辑文件并勾选公开。拒绝或通过均释放待审配额。待审文件不自动过期。

拒绝后只由待审区引用的对象可能立即删除，恢复旧的待审内容需要对应的完整备份。升级时应用会自动创建审核数据表。已有 Nginx 实例如需接受超过 9 MiB 的访客上传，请同步更新 client_max_body_size。部署脚本不由后台热更新自动替换。
## 公告板和更新速度

管理员可在「公告板」新建、编辑、撤下或删除公告，取消发布勾选可以保存草稿。已发布的纯文本公告按更新时间展示在下载中心和所有分享页面。加密分享在通过密码验证后显示。已发布内容在下载中心公开可见，请勿放入密码或私密信息。

GitHub 订阅沿用 ETag。Release 附件有 SHA-256 摘要时与最近版本比对，内容未变则跳过下载。至少 16 MiB、大小已知且具备强 ETag 或 GitHub SHA-256 摘要的附件和分支文件会尝试三路并行。额外请求不支持 Range 或版本不一致时沿用原连接单路传输。没有使用公共代理，实际效果受节点链路和 GitHub 限流影响。

新版 upgrade.sh 优先比对远程提交，未变化时免下载源码包。更新时优先使用本地 npm 缓存，网络错误会重试，失败后回退浅克隆。已有实例的 root 升级脚本需单独更新。检查可信源码后，在目标服务器上从已核实的仓库目录执行 sudo install -m 755 upgrade.sh /opt/cloudshare/upgrade.sh，不会触发更新或重启。
