# 问题：内存气球来回充放，虚拟机空闲时宿主机 CPU 仍占 77%–217%

- 记录日期：2026-12-01。
- 发现方式：在宿主机上排查卡顿时发现 `com.apple.Virtualization.VirtualMachine`（pid 66150）长期高 CPU。
- 运行版本：`fabo 0.7.0-7-ge2e2f71-dirty`（`/Applications/Fabo.app`）。仓库当前在 0.8.0，先核对气球相关代码在两者之间有没有变。
- 虚拟机配置：`{"cpus":8,"memory_mib":12288}`，已运行约 28 小时。
- 状态：已修（未发版）。根因和修复见文末「根因（已核对代码）」和「修复与验证」。下面「推断的机制」一节保留原样，与代码不完全一致。

## 现象

虚拟机内部几乎空闲，宿主机上虚拟机进程却持续高 CPU。

| 位置 | 指标 | 实测 |
|---|---|---|
| 宿主机 | 虚拟机进程 CPU | 77%–217%，波动大 |
| 虚拟机内 | 8 核 5 秒的 CPU 时间 | 约 97% 空闲（user +55、sys +27、idle +3853、softirq +32 jiffies） |
| 虚拟机内 | k3s 节点（`kubectl top node`） | 143m，1% |
| 虚拟机内 | 全部 Pod 合计 | 约 50m |
| `docker stats` | `fabo-k8s` 容器 | 16.5% |

## 测量（虚拟机内，10 秒平均，每秒）

取自 `/proc/vmstat` 和 `/proc/diskstats`：

| 指标 | 每秒 |
|---|---|
| `balloon_inflate` | 31,744 页（约 124 MB） |
| `balloon_deflate` | 52,608 页（约 205 MB） |
| `vda` 读 | 约 599 MB |
| `vda` 写 | 36 KB |
| `workingset_refault_file` | 107,399 页 |
| `pgscan_kswapd` | 105,888 页 |
| `pgsteal_kswapd` | 96,550 页 |
| `pgscan_direct` | 56,031 页 |
| `pgmajfault` | 343 |

累计值（开机 28 小时）：

- `balloon_inflate` 4,424,383,358 页，`balloon_deflate` 4,422,390,398 页。按 4 KB 一页约 17 TB。
- `nr_balloon_pages` 1,992,960 页，气球当前占约 7.6 GB。
- `pgscan_kswapd` 约 85 亿页，`pgscan_direct` 约 12.6 亿页，`allocstall_normal` 47,917，`oom_kill` 0。

内存构成（`/proc/meminfo`）：

| 项 | 值 |
|---|---|
| MemTotal | 12,318,832 kB |
| MemFree | 541,968 kB |
| MemAvailable | 843,988 kB |
| Cached | 472,292 kB |
| AnonPages | 1,924,280 kB |
| Slab | 94,528 kB |
| SwapTotal | 0 |

压力指标（`/proc/pressure`）：memory `some avg10=3.52`，cpu `some avg10=1.72`，io `some avg10=0.53`。

## 推断的机制

1. 气球充气，把内存还给宿主机，虚拟机里的页缓存被回收。
2. 程序要用的文件页不在内存里，从 `vda` 重读（`workingset_refault_file` 很高，读 599 MB/s 而写几乎为 0）。
3. 内存吃紧，气球放气。
4. 出现空闲内存，气球再次充气。回到第 1 步。

宿主机的 CPU 花在 virtio-blk 读和气球操作上。充气和放气同时都在每秒上百 MB 的量级，说明控制回路在振荡，没有迟滞。

## 负载的影响

- 当时运行的容器：`fabo-k8s`（k3s v1.37.1，`pharma-smoke` 命名空间 9 个 Pod 加系统 Pod）、`WeKnora-redis`、`buildx_buildkit_fabo-build0`（暂停）。
- 同一天 16:48 `fabo-k8s` 停止后，虚拟机进程 CPU 降到约 20%。约 3 小时后 k8s 再次启动，回到 77% 以上。
- 负载需要的页缓存越多，振荡越严重。负载本身的 CPU 很低。

## 入口

- `engine/cmd/fabo-daemon/balloon.go`、`balloon_test.go`
- `engine/cmd/fabo-daemon/supervisor.go`、`guest_darwin.go`、`main.go`、`relay_darwin.go`（都出现了 balloon）

## 可能的修法（未验证）

- 给目标值加迟滞和最小调整间隔，充气和放气之间留死区。
- 充气只收回真正空闲的内存，不把页缓存算作可回收，或者给页缓存留下限。
- 给气球设上限，或者给虚拟机可用内存设下限（例如不低于工作集加一段余量）。
- 用虚拟机内的 `workingset_refault_file`、memory PSI 作为反馈：出现回读或压力就停止充气并放气。

## 复现与验证方法

在任一容器里读虚拟机全局的计数（`/proc/vmstat`、`/proc/diskstats`、`/proc/meminfo`、`/proc/pressure/*` 不受容器命名空间限制）：

```sh
docker exec fabo-k8s sh -c '
s() { grep -E "^(pgscan_kswapd|pgsteal_kswapd|pgscan_direct|pgpgin|workingset_refault_file|balloon_inflate|balloon_deflate) " /proc/vmstat; }
s > /tmp/a; sleep 10; s > /tmp/b
paste /tmp/a /tmp/b | awk "{printf \"%-26s %10.0f\n\", \$1, (\$4-\$2)/10}"
grep nr_balloon_pages /proc/vmstat; head -1 /proc/pressure/memory'
```

宿主机一侧：`top -l 6 -s 2 -pid <虚拟机进程 pid> -stats cpu`。

修好的判据：负载不变时，`balloon_inflate` 与 `balloon_deflate` 的速率接近 0，`vda` 读和 `workingset_refault_file` 降到每秒个位数 MB 以内，宿主机上虚拟机进程的 CPU 接近虚拟机内部的实际用量。

## 没有查的

- 气球策略的实现，以及 0.7.0 到 0.8.0 之间它有没有改过。
- 每秒 599 MB 读的是哪些文件。
- 重启引擎后多久重新进入振荡。

## 根因（已核对代码）

- 0.7.0-7-ge2e2f71 到 0.8.0 之间，`engine/cmd/fabo-daemon/balloon.go` 和客户机侧采样没有改动。运行版本带 `-dirty`，所以用实测 target 序列核对：每次 +1024 MiB、每秒 −256 MiB，与这份代码的常量一致。
- 旧策略把目标设为「已用 + 256 MiB」。「已用」是根 cgroup 的 anon + shmem + kernel，不含页缓存。
- 目标是宿主机眼里的虚拟机内存大小。客户机开机时内核保留约 258 MiB（12,288 MiB − MemTotal 12,030 MiB），这部分不在「已用」里。所以按这个目标，客户机可用内存约等于「已用 − 2 MiB」，目标永远满足不了。
- 每秒缩 256 MiB，缩到底时客户机停顿，PSI 通知让宿主机加 1 GiB。下一秒又开始缩，没有保持期。结果是每 4–5 秒充放各约 1 GiB，与实测的约 52,000 页/秒一致。
- 停顿时页缓存被挤掉，程序文件从 `vda` 重读，这是 599 MB/s 读的来源。
- 2026-12-01 21:00 复测（`fabo-k8s` 已停，只有 `WeKnora-redis`）：`memory_used_mib` 330，与 `AnonPages` 327 MB 一致。target 在 842–1866 MiB 之间循环，充气、放气仍各约 52,000 页/秒。说明问题不在「已用」算错，而在目标公式和控制回路本身。

## 修复与验证

修复把宿主机策略换成上游 Kiri #891 的原样，另加两条。详细规则在 `docs/desktop-overview.md` 的动态内存小节。

- 客户机上报 `Balloon:` 和 `Committed_AS:`，线协议升到 0.7。
- 需求按「虚拟机内存 − 气球 − MemAvailable」算，这样内核保留和不能丢的页缓存都计入。目标是需求加 headroom（虚拟机内存的四分之一，512 MiB 到 2 GiB）。MemAvailable 低于 headroom 时不缩。
- 停顿时目标加 1 GiB，峰值保持 60 秒，之后每 5 秒降 64 MiB。
- Fabo 另加：客户机只在整个虚拟机发生回收（`allocstall_*` 或 `pgscan_kswapd` 增长）时才发 MemoryPressure。
- Fabo 另加：有运行中容器时，下限是虚拟机内存的四分之一；最后一个容器停止后，这个下限保留 60 秒。

审查中试过、后来去掉的规则：停顿退避（保持期加倍）、按 memcg 事件否决停顿、按 MemAvailable 忽略停顿。每条都有审查者构造出的失败场景：把目标钉在上限、挡住真正的虚拟机级停顿、或挡住需要的增长。

在独立的 dev 引擎（`~/.fabo-dev`，8 核 12,288 MiB）上实测，每 10 秒采一次，数值是每秒平均。宿主机 CPU 是虚拟机进程在 `top` 里的读数。

| 场景 | 版本 | target | 充气 | 放气 | `vda` 读 | refault | 宿主机 CPU |
|---|---|---|---|---|---|---|---|
| 只有一个 redis | 旧 | 282–1306 MiB 来回 | 约 57,000 页 | 约 56,000 页 | 50–345 MB | 12,000–87,000 页 | 1.3–31% |
| 只有一个 redis，5 分钟 | 新 | 3072 MiB 不动 | 0 | 0 | 0 | 0 | 0.7–0.9% |
| 容器循环读 3 GiB 文件，10 分钟 | 新 | 3456–4544 MiB 慢循环 | 1,911 页 | 1,747 页 | 约 14.6 MB | 3,647 页 | — |
| 同上，加一个 48 MiB 上限内重度抖动的容器，10 分钟 | 新 | 3648–5696 MiB | 2,211 页 | 1,747 页 | 容器自身抖动 | 容器自身抖动 | 175–234%（来自抖动容器本身） |
| 只有 48 MiB 上限内的抖动（根 PSI 约 11%） | 中间版本：新策略加退避，没有过滤 | 一直 12,288 MiB（上限） | — | — | — | — | — |
| 只有 32 MiB 上限内的抖动（根 PSI some avg10 72%，全局回收计数为 0），5 分钟 | 新 | 3072 MiB 不动 | 0 | 0 | 容器自身抖动 | 容器自身抖动 | 700–870%（来自抖动容器本身） |

- 第 3 行是上游策略的已知代价：热文件工作集大于 headroom 时，约 2–3 分钟一轮，每轮约 1 GiB。
- 第 4 行的 `vda` 读、refault 和宿主机 CPU 来自那个容器在自己上限内的重读，与气球无关。
- memcg 抖动的 10 秒里，`allocstall_*`、`pgscan_kswapd`、`pgscan_direct` 都不变，容器 `memory.events` 的 `high` + `max` 增加约 53,000 次。所以在安静的虚拟机里，客户机过滤能挡掉这类停顿。

还没有做的：在你的引擎上用 `pharma-smoke` 实测。这需要安装这次的构建并重启引擎，`fabo-k8s` 也已在 12:57Z 自行退出（exit 0）。
