# Kubernetes、迁入、打包、USB、基准、raw 与 MCP 命令

这五组命令对照 `/Users/mike/source/project/tmp/kiri` 的 `a649319` 实现。公开入口为 `fabo`；资源名、context、标签、`FABO_*` 环境变量和 socket 都使用 Fabo 的名字。`AGENTS.md` 已记录本地参考源码路径。`fabo pack` / `fabo unpack` 和 `fabo mcp` 是 Fabo 自己加的，上游没有对应命令。

## 命令与状态归属

| 命令 | 用途 | 状态与边界 |
| --- | --- | --- |
| `fabo k8s start [--use]`、`stop`、`status`、`delete`、`set [--lan on\|off] [--tls-san NAME,…] [--port N] [--ingress on\|off] [--version TAG\|default] [--k3s-arg ARG]… [--clear-k3s-args]` | 单节点 k3s 集群 | 当前实例的 Docker API、`fabo-k8s` 容器和卷；设置在实例目录的 `k8s.json` |
| `fabo import [orbstack\|desktop-linux] [--list \| --json \| image\|volume\|container NAME]` | 从另一 Docker context 复制资源 | 默认源为 `orbstack`，目标始终是当前实例的 socket；`--json` 输出清单供桌面使用 |
| `fabo import --sources` | 列出本机可迁入的源引擎（JSON） | 只读 docker context，不要求引擎在线；指向当前实例的 context 不列出 |
| `fabo context [use NAME]` | 读出或切换 plain docker 使用的 context（macOS） | 无参数时输出 `{"current","ours","app"}`；`DOCKER_CONTEXT` 优先，`/var/run/docker.sock` 属于本实例时 `default` 视为本实例。`use` 本实例时先写入其 context，`default` 清除选择，其他名字须已存在 |
| `fabo usb [list\|ls]`、`attach DEVICE`、`detach DEVICE` | 设备枚举与 macOS USB 透传 | 位置、VID:PID 或名称匹配，歧义拒绝；Linux 使用本机设备与 `--device` |
| `fabo usb list --json` | 窗口 USB 页读取的设备清单 | `{"can","error","devices":[{"busid","name","id","kind","speed","path","inFabo","since"}]}`；`can` 在 macOS 为 `attach`（`busid` 是位置，`inFabo` / `since` 来自引擎的 `GET /fabo/usb`，不唤醒 VM），Linux 为 `none`（`busid` 是设备节点，`path` 优先串口）。枚举失败写进 `error`，退出码仍为 0 |
| `fabo usb helper remove` | 删除 macOS 特权 helper | 仅删除本 flavor 的 helper、LaunchDaemon 和 socket；`setup --uninstall` 也清理它 |
| `fabo usb fake serial\|mouse [OPTIONS]` | 无硬件 USB 端到端测试 | 与物理设备共用 USB/IP；支持 `--location`、`--stall-once`、`--unplug-after`、`--reports` |
| `fabo bench [--runs N] [--image IMAGE] [--network none\|bridge] [--only fabo\|orbstack\|docker]` | 容器创建至删除的延迟 | 默认 50 次，另有 5 次预热；输出 p50、p99、均值，分别测 API 和 CLI |
| `fabo raw pull IMAGE`、`images`、`rmi IMAGE...`、`run [OPTIONS] IMAGE [COMMAND...]` | 绕过 Docker API 使用独立 guest | 当前实例的 `raw/` 目录，独占锁；不连接 daemon、不恢复其容器 |
| `fabo share PORT\|HOST:PORT\|CONTAINER [NAME \| --name N] [--no-reserve] [--json]`、`fabo PORT [NAME]` | 本机端口或容器的公网 HTTPS 地址 | 隧道由引擎托管，命令那条请求就是租约，退出或 Ctrl+C 即关闭；需要引擎在线和已登录的中继 |
| `fabo share login [--server HOST] [--token T \| --dev [LOGIN]]`、`logout`、`status [--json]`、`names`、`reserve\|release NAME` | 共享账号与保留名 | 账号在实例目录的 `share.json`（0600），只对其中继有效；换中继清空 token 并先关闭链接 |
| `fabo domains [local on\|off]`（Windows） | `*.fabo.local` 的 NRPT 规则与 `127.0.0.1:53` 应答 | 转给 fabo-win 的控制管道，开关时弹一次 UAC；Windows 上没有 `https` 子命令，见 [Fabo for Windows](windows.md) |
| `fabo hostrelay`（WSL 内部） | 把 Windows 回环地址上的代理中继进 WSL | 只由 fabo-win 经 `wsl.exe` 启动，帧走 stdin / stdout；Windows 的 `bin\fabo.exe` 不提供，见 [Fabo for Windows](windows.md) |
| `fabo engine restart` | 让引擎换成当前安装的版本 | 替换 app 不会重启已在运行的引擎。macOS：先 `POST /fabo/sleep` 优雅停止工作负载，再 `launchctl kickstart -k` 本实例的 LaunchAgent，等新引擎以本版本号应答；配了重启策略的容器自动拉起。引擎不由本实例的 LaunchAgent 运行时报错。Linux 提示 `sudo systemctl restart fabo` |

透传 docker 命令（`fabo ps` 等）前，启动器比较自己与引擎的版本，不一致时在 stderr 提示用 `fabo engine restart` 统一版本，不影响命令输出。开发版启动器（`0.0.0-dev`）不比较。

`k8s`、`import` 和物理 USB attach 需要当前引擎在线。`FABO_SOCKET` 只覆盖 Docker API 的目标，不改变 flavor 的设置、kubeconfig 或 raw 状态目录。自动化验证应同时隔离 HOME、Docker 配置和 socket。

```mermaid
flowchart TD
    CLI[fabo] --> K8s[k8s：节点与 kubeconfig]
    CLI --> Import[import：源 context → 当前实例]
    CLI --> USB[usb：设备或软件设备]
    CLI --> Bench[bench：API / CLI 延迟]
    CLI --> Raw[raw：独占镜像存储与 guest]
    K8s --> API[当前实例 Docker API]
    Import --> Docker[Docker CLI save / load / tar]
    Docker --> API
    USB --> Tunnel[USB/IP socket]
    Tunnel --> API
    Bench --> API
    Bench -->|当前引擎离线且 network none| Raw
    API --> Daemon[Go daemon 与 guest]
    Raw --> Offline[独立 guest 生命周期]
```

## Kubernetes

```sh
fabo k8s start --use
fabo k8s status
fabo k8s set --port 16443 --tls-san dev.example.test
fabo k8s set --ingress on
fabo k8s set --version v1.36.2-k3s1 --k3s-arg --disable=servicelb
fabo k8s set --version default --clear-k3s-args
fabo k8s stop
fabo k8s delete
```

默认使用 `rancher/k3s:v1.37.1-k3s1` 镜像，特权容器、持久卷、`unless-stopped` 重启策略与宿主目录共享。启动等待节点 Ready，写入 CoreDNS 宿主名称配置；默认为回环 API，`set --lan on` 才监听所有 IPv4 接口。默认端口 6443 被占用时，启动在其后 20 个端口内寻找空闲端口；显式设置被占用的端口会报错。

`set` 的其余设置：

| 选项 | 作用 |
| --- | --- |
| `--ingress on\|off` | 打开时 k3s 不带 `--disable traefik`，启动自带的 Traefik。默认关闭，与上游相同 |
| `--version TAG\|default` | 节点镜像改用 `rancher/k3s:TAG`。标签只能含字母、数字、`.`、`_`、`-`，最长 128 字节。`default` 或空值恢复默认版本。换版本时先拉取镜像，拉取失败则不保存设置、不动节点 |
| `--k3s-arg ARG` | 追加到 `k3s server` 末尾，可重复，最多 64 个，每个最多 512 字节，不能含控制字符。同一次 `set` 里出现的全部 `--k3s-arg` 替换已保存的列表 |
| `--clear-k3s-args` | 清空已保存的额外参数 |

每个选项也可以写成 `--flag=value`，例如 `--k3s-arg=--disable=servicelb`。额外参数排在 Fabo 自己的参数之后。`--ingress on` 和 `--k3s-arg --disable=traefik` 同时存在时，Traefik 仍然关闭。`status` 和 `set` 输出当前的全部设置。三项都是默认值时，节点标签 `dev.fabo.k8s.config` 与旧版本相同，升级后已有节点不会重建。

存储不需要额外设置：k3s 自带的 `local-path` 是默认 StorageClass，PVC 不写 `storageClassName` 也能绑定。PV 数据在节点的 `/var/lib/rancher/k3s/storage`，属于 `fabo-k8s` 卷，`stop` / `start` 和改设置后保留，`delete` 时删除。`/Users`、`/Volumes`（Linux 为 `/home`、`/mnt`、`/media`）按原路径挂进节点，`hostPath` 可以直接用这些目录。要把 PV 放到别的位置，用 `--k3s-arg --default-local-storage-path=PATH`。

### Ingress 与容器域名

打开 `--ingress` 后，Ingress 的 `host` 写成 `NAME.fabo.local` 或 `NAME.fabo.localhost`，就能从本机浏览器访问：

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: shop
spec:
  rules:
    - host: shop.fabo.localhost
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: shop
                port:
                  number: 80
```

请求先到引擎的容器域名路由（默认 80 / 443，见 [Container domains](desktop-overview.md#container-domains)）。名字匹配到运行中的容器时，仍然交给该容器。没有容器匹配、且集群有 TCP 80 的 LoadBalancer 时，路由把请求原样转给节点的 80 端口，Host 头不变，由 Ingress 控制器按 `host` 分发。Fabo 后缀以外，只有 `localhost`、`*.localhost` 和 IP 地址会转给集群，其他 Host 返回 404。HTTPS 由路由用本实例的 CA 终止，再以 HTTP 转给集群。

LAN 模式下，LoadBalancer 转发绑定 `0.0.0.0`，会像容器发布的端口一样从路由手里拿走 80 / 443。这时请求直接到 Ingress 控制器：HTTP 照常可用，HTTPS 使用控制器自己的证书，而不是 Fabo 的 CA。自己装的 ingress-nginx 等控制器，只要它的 Service 是 TCP 80 的 LoadBalancer，也走同一条路。

Traefik 默认不信任来访的 `X-Forwarded-*` 头，所以经 HTTPS 访问时，后端看到的 `X-Forwarded-Proto` 仍是 `http`。如果应用按这个头跳转到 HTTPS，用 k3s 的 `HelmChartConfig` 给 Traefik 打开 `forwardedHeaders.insecure`。

运行中修改设置会重建节点，保留集群卷；已停止的节点下次启动应用设置。`delete` 删除节点及卷，只忽略资源不存在的 404，其他失败返回错误。

导出的专用 kubeconfig 位于实例目录的 `kubeconfig`，同时合并到 `KUBECONFIG` 的第一个非空路径或 `~/.kube/config`。仅 `--use` 改变当前 context；已有其他 cluster、context、user、注释和换行格式保留。写入权限 0600，原文件备份为 `.bak.fabo`，支持现有符号链接。无法安全处理的 JSON、flow-list 或重复顶层键直接拒绝覆盖。删除仅移除本实例的条目。

与上游的剩余差异：当前在 `start`、`status` 时同步 kubeconfig，尚未挂接 daemon 启动时的后台同步。迁移或重启后需要刷新时运行 `fabo k8s status`。

## 从其他引擎迁入

```sh
fabo import orbstack --list
fabo import orbstack
fabo import desktop-linux volume app-data
```

镜像通过 `docker save | load`，卷通过源端只读挂载和 tar 管道复制，保留文件所有者与权限。失败时终止并清理本次临时容器，删除本次新建的部分目标卷；若清理失败则明确报告残留位置。不存在的源卷在创建 helper 前拒绝，避免 Docker 自动创建空源卷。

整批导入跳过目标已有资源、悬空镜像标签和 64 位十六进制匿名卷。单独指定已有目标卷会拒绝覆盖。容器按 inspect 的配置和支持的 HostConfig 字段重建，保留网络名称/别名，始终保持停止。与上游一样，不复制容器可写层、不迁移宿主 bind 目录、不完整复制自定义网络的驱动/IPAM 参数。需要应用一致性快照时，应先停止源端写入。

桌面的设置 → 导入使用同一组命令：`--sources` 找出已安装的源（context 存在，并用 5 秒内的 `docker version` 判断是否在运行），`<source> --json` 读出清单（`images` / `volumes` / `containers`，每项含 `name`、`detail`、`have`、`anonymous`），再逐项调用 `<source> <kind> <name>` 并显示每项结果。桌面的「切换到 Fabo」用 `fabo context` 判断 docker 是否仍指向其他引擎，并用 `fabo context use` 切换与切回。

源端会运行短暂的只读卷 helper；原有镜像、容器和卷数据不删除或修改。源 context 若指向目标同一 Unix socket，命令直接拒绝。

## 容器打包与导入

```sh
fabo pack shop-web-1 shop-db-1 -o shop.fabopack
fabo pack --project shop
fabo unpack --start shop.fabopack
```

`pack` 把容器连同它们里面的改动、卷里的文件和自定义网络写进一个 `.fabopack` 文件。文件是 gzip 压缩的 tar，依次包含：

- `manifest.json`：每个容器的创建参数、卷和网络的定义
- `images.tar`：每个容器 commit 后的镜像，标签为 `fabo-pack/<容器名>:<时间>`；一次 save，共享的层只存一份
- `volumes/<n>.tar`：卷里的文件，保留属主和权限

容器在运行时也可以打包，commit 时会短暂暂停它；数据库这类边运行边写的卷，要得到一致的快照，先停止容器。写完后 commit 出的临时标签会从源引擎删掉，包写完整之前只存在 `.partial` 临时文件里。卷的内容通过一个只挂载卷、只跑 `sleep` 的 helper 容器读写，所以停止的容器也能打包。helper 优先用本地已有的 busybox 或 alpine，都没有时才拉 `alpine:latest`。宿主机目录的 bind 挂载只记录路径，不复制内容；绑定宿主目录的 local 卷和其他驱动的卷只带定义。

`unpack` 先检查名字，任何容器名或具名卷已经存在就直接拒绝，什么都不改；匿名卷重名时换一个新名字。随后依次加载镜像、创建缺少的网络和卷、按原配置创建容器（停止状态），再把卷的文件写回去。中途失败会删除本次创建的容器、卷和网络，已经加载的镜像保留。这台机器上不存在的 bind 源路径会跳过并提示。`--start` 只启动打包时正在运行的容器。Compose 标签原样保留，导入后仍按项目分组。

镜像页单独打包镜像：每行的打包按钮（开着右侧面板时在面板标题栏）把镜像连同它的全部标签写成 `docker save` 格式的 `.tar`，任何 Docker 都能 `docker load`；工具栏的"导入"读取 `.tar` 以及 gzip、zstd、bzip2、xz 压缩的归档。这两个操作由桌面端直接调用引擎的 `/images/get` 和 `/images/load`，不经过 `fabo`；文件写完整之前同样只存在 `.partial` 临时文件里。

桌面端：容器页工具栏的"导入"选择 `.fabopack` 文件，执行 `unpack --start`；单个容器的"更多"菜单、多选栏和 Compose 项目面板里的"打包"选择保存位置（默认在"下载"），执行 `pack`。

## USB 实现与验证边界

macOS 枚举和捕获由 `fabo-daemon usb` 承担，使用 IOUSBHost；CLI 可以保持 `CGO_ENABLED=0`。首次物理 attach 按需安装 root helper，会出现系统管理员授权窗口。每个设备有独立子进程，通过 UNIX fd 传递已连接的 USB/IP socket；helper 校验调用 UID、设备位置和描述符类型，不接收任意文件路径。设备解绑、断连或 helper 结束后释放捕获。

`engine/internal/usbhost` 隔离设备枚举、macOS 原生调用和 USB/IP 协议，供 launcher 与 daemon 共用。USB/IP 按端点保持顺序，区分排队取消与运行中取消，断开后中止阻塞传输并回收 worker；等时传输返回不支持。软件串口覆盖 CDC ACM 控制与 bulk 流，鼠标覆盖 HID interrupt；stall 故障会保持 halted 状态直到驱动 CLEAR_FEATURE，防止恢复期间提前消费数据。

物理 USB 捕获及 root helper 安装需要实机设备专项验证；本轮只做真实枚举、helper 边界测试及软件设备端到端测试，没有接管用户的 USB 硬件。Linux/WSL 的设备说明与枚举代码已编译，未做 Linux 实机验证。

## Share

`fabo share` 对照上游 `crates/kiri/src/share.rs`，线协议与 `kiri-share-proto` 逐字节一致（`engine/sharewire` 的测试比对上游 Rust 生成的帧）。上游的中继是闭源服务；Fabo 的中继 `fabo-edge` 在单独的私有仓库里，本仓库只有线协议和客户端。

- 只有端口或 `host:port` 能用简写 `fabo 3000 [NAME]`；容器名要写 `fabo share web`。简写判定不会和任何 docker / Fabo 子命令冲突（有测试覆盖）。
- 第二个位置参数或 `--name` 是想要的名字：名字还空着且账号的名额没用完，就先保留（`Reserved https://NAME.DOMAIN for you`）；否则得到 `NAME-xxxxxx`。`--no-reserve` 跳过保留。
- 输出与上游一致：`● linked`、`● live URL`，每个请求一行 `HH:MM:SS METHOD STATUS PATH N ms SIZE`，以及 `! notice`、`↻ reason — reconnecting in Xs`、`● back online`。`--json` 每行一个事件。中继拒绝或远端关闭时，命令以非零码退出（`the tunnel closed`）。
- `fabo share login` 默认走 GitHub 设备码：打印代码并打开浏览器，由引擎在后台轮询，命令每 2 秒查询一次结果。`--token` 用于运维发放的 token，`--dev` 只适用于 `-dev` 中继。

验证：本仓库有 sharewire（含上游固定帧）和 sharetunnel 对着独立手写的假中继的测试；需要真实中继的测试（流控、小窗口、半关闭、慢 stream、重启后保持地址、额度等待与恢复）在中继仓库的 `e2e` 里，那里引用本仓库的 `engine/sharewire` 和 `engine/sharetunnel`。引擎 `/fabo/share` 的租约、观察者、换中继、过期登录结果，以及 `fabo share` 命令的端到端测试原先依赖进程内的真实中继，中继拆出后本仓库不再覆盖。2026-11-15 用开发版引擎、本机自签名中继和真实 nginx 容器（不带 `-p`）实测：访问、404 透传、请求行、Ctrl+C 回收、`fabo PORT` 简写、窗口路径创建的链接、VM 休眠后首次访问唤醒（0.9 秒返回 200）、token 撤销。尚未在公网服务器和真实 GitHub OAuth App 上验证。

## 基准与 raw

API 基准先订阅 `wait?condition=removed`，再启动容器，确认成功退出和自动删除后结束计时。CLI 基准使用同一 Docker CLI 和各引擎的指定 socket，避免当前 context 影响比较。镜像应提前拉入各待测引擎；离线外部引擎跳过。当前引擎离线时，仅 `--network none` 可以回退到独立 guest 的协议基准。结果是本次运行的测量值，不替代 README 中保留的上游历史数据。

```sh
fabo raw pull alpine:latest
fabo raw run --rm --timings -e CHECK=yes -u 1234 -w /tmp alpine sh -c 'id; echo "$CHECK"'
fabo raw images
fabo raw rmi alpine:latest
```

raw 支持镜像 Entrypoint/Cmd、环境变量覆盖、用户、工作目录、stdout/stderr 和退出码；只支持 `--network none`。`--rm` 清理该次可写层，`--timings` 报告启动和 guest 阶段耗时。并发访问同一个 raw 存储在启动 guest 前因独占锁失败。macOS 使用 bundle 的内核/Go initramfs，源码验证可用 `FABO_GUEST_DIR`；Linux 使用 `FABO_AGENT` 或相邻的 `fabo-init`。

与上游的存储差异：Go raw 使用独立 `~/.fabo[-flavor]/raw`，不共享 daemon 或 Rust 的镜像索引/数据盘。`images` 输出规范化镜像名、配置 digest、字节大小和层数，未复刻 Rust 的显示格式及拉取时间列。

## 给 agent 的 MCP

`fabo mcp` 在 stdin/stdout 上运行只读的 Model Context Protocol 服务（JSON-RPC 2.0，按行分隔，协议版本 `2025-06-18`）。它只发 GET 请求，不启动、停止、删除或拉取任何东西；写操作仍交给 agent 已有的 `docker` / `docker compose`。每个工具都带 `readOnlyHint`，结果同时给文本和 `structuredContent`。

| 工具 | 内容 |
| --- | --- |
| `engine_info` | 引擎版本、容器与镜像数量、虚拟机是否醒着、本地地址后缀和端口 |
| `list_containers` | 容器名、镜像、状态、Compose 项目与服务、端口、本地地址；可按 `project`、`running` 过滤 |
| `container_logs` | 最近 `tail` 行（默认 200，上限 5000），可用 `grep` 和 `level`（error / warn / info / debug）筛 |
| `compose_projects` | 每个项目的工作目录、配置文件、Compose 版本、服务和运行数 |
| `find_local_images` | 按仓库分组的本地镜像：标签、大小、创建时间、正在使用它的容器；Docker Hub 的完整写法折回 `postgres:17` 这样的常用名 |
| `image_scan` | 镜像的漏洞扫描结果；还没扫描时返回 `scanned: false` |

`initialize` 的说明要求 agent 写 compose 文件、`docker run` 或 `FROM` 之前先调 `find_local_images`：本地已有大版本一致、变体合适的镜像就沿用，不另拉标签，也不悄悄换成另一个变体。本地地址按桌面端的规则算：`dev.fabo.domain` 标签优先，其次 `服务.项目`，最后容器名，再接上 `fabo domains` 的后缀、协议和非默认端口。

注册到 agent（路径换成实际的 `fabo`）：

```sh
claude mcp add fabo -- /Applications/Fabo.app/Contents/MacOS/fabo mcp
```

`FABO_SOCKET` 照常覆盖目标引擎，其他实例可以这样接：`claude mcp add fabo-dev -e FABO_SOCKET=$HOME/.fabo-dev/run/docker.sock -- /path/to/fabo mcp`。

## 2026-11-13 验证

- `make check`：engine vet、race tests，desktop vet/tests，以及 Linux ARM64 vet/测试交叉编译。Linux 的 `-exec true` 只证明编译。
- 当前源码构建的 macOS daemon、guest 和纯 Go CLI；内核与空盘模板只读复用已安装的 Kiri。
- 独立 k3s 节点 Ready、真实 TLS API、端口修改、ConfigMap 状态保留、启停、kubeconfig 合并/删除，其他 context 字节级保持不变。
- 两套独立 Go 引擎模拟源/目标 context，验证迁入内容、UID/GID/权限、停止容器、网络及别名、重复导入跳过与缺失源卷失败。未连接真实 OrbStack / Docker Desktop 数据。
- `tests/usb.sh`：41 通过、0 失败；未启用可选的自定义空闲超时一项。覆盖 1 MiB 回环、重复开关、stall、取消、断连、多设备、VM 生命周期与鼠标输入。
- raw 环境/用户/工作目录、stderr、退出码 37、1 MiB 输出；API / CLI 的 none、bridge 基准与离线 raw 基准实际运行。

结果与产物指纹归档在 `target/cli-alignment-check/`。未运行完整 `tests/e2e.sh`、物理设备捕获、真实外部引擎迁移或应用发布。
