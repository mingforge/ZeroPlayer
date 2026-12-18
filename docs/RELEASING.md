# 发版与旧版清理

## 只保留最新版

每版发布完成后，可以删除全部旧版本 Release，只保留：

- 最新版 Release（如 `v1.2.0`）
- `protocol-latest` Release —— 协议热更新通道，代码写死从
  `releases/download/protocol-latest/protocol-profile.json` 拉取，
  **永远不能删**
- 全部 tag —— 删 Release 不删 tag，源码版本点保留、可按 tag 重建

## 为什么删旧版不影响更新

三条更新路径都不依赖旧 Release：

1. **自更新检查**只读最新版清单
   （`releases/latest/download/update-<平台>.json`）。
2. **delta 更新**：`mygo.config.ts` 里 `deltas: 1`，只给紧邻的上一版
   生成 delta，delta 资产放在新版自己的 Release 里。构建新版时需要
   上一版的 tar.gz 做差分基底，所以清理顺序是：先发新版、确认发布
   成功，再删旧版——此时上一版已经用完，下一版的基底是当前最新版。
3. **全量回退**：比上一版更老、或 delta 应用失败的客户端，直接下载
   最新版 Release 里的全量包，不需要任何旧 Release。
4. **协议热更新**走 `protocol-latest`，与版本 Release 无关。

## 清理步骤

1. 新版 Release 发布完成，确认它被标记为 latest、资产齐全。
2. 确认 `protocol-latest` 的 `protocol-profile.json` 可下载。
3. 删除最新版之前的全部版本 Release（保留 tag）。
4. 回读 Releases 列表，确认只剩最新版 + `protocol-latest`。

## 代价

删掉的旧版不能再下载或回滚，旧下载链接 404；各版说明在
`CHANGELOG.md` 里仍有记录，源码可按 tag 检出重建。
