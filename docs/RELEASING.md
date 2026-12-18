# 发版与旧版清理

## 保留最近 5 个版本

仓库固定保留最近 **5 个版本 Release**，另加协议热更新通道：

- 最近 5 个版本 Release（如 `v1.2.1`、`v1.2.0` 及之后滚动保留）
- `protocol-latest` Release —— 协议热更新通道，代码写死从
  `releases/download/protocol-latest/protocol-profile.json` 拉取，
  **永远不能删**，不计入 5 个版本名额
- 全部 tag —— 删 Release 不删 tag，源码版本点保留、可按 tag 重建

每发一版，发布完成后删除超出最近 5 版的旧版本 Release（保留 tag）。
版本总数不足 5 版时不删。

## 为什么这样不影响更新

更新路径不依赖被删的旧 Release：

1. **自更新检查**只读最新版清单
   （`releases/latest/download/update-<平台>.json`）。
2. **delta 更新**：`mygo.config.ts` 里 `deltas: 3`，给前三个版本
   生成 delta，delta 资产放在新版自己的 Release 里。保留最近 5 版
   保证构建新版时三个 delta 基底的 tar.gz 都还在 GitHub 上。
3. **全量回退**：比前三版更老、或 delta 应用失败的客户端，直接下载
   最新版 Release 里的全量包，不需要任何旧 Release。
4. **协议热更新**走 `protocol-latest`，与版本 Release 无关。

## macOS 不阻塞发布

Mac runner 容量不足时会长时间排队甚至被 GitHub 取消（2026-12-19
v1.2.1 连遇两次）。`build.yml` 里 macOS 是独立 job，不在 publish 的
依赖里：Windows/Linux 成功即发布，mac 资产没到时 Release 说明会标注
「macOS 版构建中」，mac job 完成后上传资产并自动撤掉标注；mac 失败或
被取消也不挡发布，说明里的标注保留，之后重跑失败 job 可后补资产。

## 清理步骤

1. 新版 Release 发布完成，确认它被标记为 latest、资产齐全。
2. 确认 `protocol-latest` 的 `protocol-profile.json` 可下载。
3. 数版本 Release（不含 `protocol-latest`）：超过 5 个时，删除
   最旧的、超出 5 版的那些（保留 tag）；不足 5 版不删。
4. 回读 Releases 列表，确认保留的是最近 5 版 + `protocol-latest`。

## 代价

删掉的旧版不能再下载或回滚，旧下载链接 404；各版说明在
`CHANGELOG.md` 里仍有记录，源码可按 tag 检出重建。
