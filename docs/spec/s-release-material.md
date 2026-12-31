# §S-RELMAT 发布物料与发布前置检查（item 1153）

发布物 = **镜像**（唯一的交付物）。目标机上没有仓库，因此「预检脚本」与「构建上下文」
两件事都必须钉在发布物/发布流程上，而不是钉在某个人的本机目录里。

## 发布物料清单

| 物料 | 载体 | 判据命令 | 期望输出 | 失败判据 |
| --- | --- | --- | --- | --- |
| 预检脚本副本 | 镜像内 `/app/release/deploy-preflight.sh` | `grep -n "app/release/deploy-preflight.sh" Dockerfile` | 命中 runtime 阶段的 COPY 行 | 无命中 |
| 脚本校验和 | 镜像内 `/app/release/deploy-preflight.sh.sha256` | `docker run --rm --entrypoint sh <image> -c 'cd /app/release && sha256sum -c deploy-preflight.sh.sha256'` | `deploy-preflight.sh: OK` | 非 OK / 文件不存在 |
| 目标机取脚本的步骤 | `docs/部署-生产.md` §5.1「目标机预检」 | `grep -n "目标机预检" docs/部署-生产.md` | 命中小节标题 | 无命中 |
| 预检在 up 之前 | 同上小节 + 「目标机升级」块 | `grep -n "deploy-preflight.sh" docs/部署-生产.md` | 升级块里 `up -d --no-build` 之前有预检调用 | 顺序颠倒 |

## 构建上下文（白名单）

`.dockerignore` 是白名单：先排掉全部顶层条目，再显式放行仓库真实内容。
本地并行 worker 的 worktree / 临时 checkout 不得进上下文。

| 判据 | 命令 | 期望输出 | 失败判据 |
| --- | --- | --- | --- |
| 真实内容不误伤 | `go test ./internal/architecture/ -run TestDockerignore -v` | 3 条用例全 PASS | 任一 FAIL（被跟踪文件被排掉 / 临时目录进了上下文 / 真实路径被排掉） |
| 体积口径可复核 | `go run ./scripts/docker-context-size.go -root <目录树>` | `excluded_top_level` 列出 worker 目录；`bytes_in_context` 只含真实内容 | 临时目录出现在 `included_top_level` |

## 预检脚本本身

| 判据 | 命令 | 期望输出 | 失败判据 |
| --- | --- | --- | --- |
| 预检回归 | `bash scripts/tests/deploy-preflight_test.sh` | `ALL PASSED` | 出现 `FAIL` 行 |
