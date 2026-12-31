[English](./README.md) | [简体中文](./README.zh-Hans.md)

# Vercel Token Pass Provider

[GitHub Releases](https://github.com/yanranxiaoxi/cpa-plugin-provider-vercel-token-pass/releases) · [GitLab Releases](https://gitlab.soraharu.com/XiaoXi/cpa-plugin-provider-vercel-token-pass/-/releases)

[CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI)（CPA）v8 原生插件，通过 AI Gateway API Key 接入
[Vercel Token Pass](https://vercel.com/docs/ai-gateway/token-pass)，只注册套餐内的模型。

本项目为非官方插件，与 Vercel 无隶属关系。

## 特性

| 功能 | 说明 |
|---|---|
| **仅限套餐模型** | 没有 `token_pass` 标记的模型不会注册，路由锁定为 `token-pass` |
| **动态模型目录** | 按 Key 从 Vercel 读取，没有内置名单 |
| **额度** | 显示套餐剩余、5 小时窗口、月度授予与重置，以及独立的普通余额 |
| **协议** | 原生支持 Chat Completions、Responses、SSE 和函数工具，其他协议由 CPA 转换 |

## 快速开始

需要支持插件的 CPA v8 及其管理面板 CPAMC。

### 1. 安装

**推荐：从官方插件商店安装**

在 CPAMC 的[官方插件商店](https://github.com/router-for-me/CLIProxyAPI-Plugins-Store)中搜索 **Vercel Token Pass Provider**，确认作者为 **XiaoXi**、插件 ID 为 `provider-vercel-token-pass`，然后安装并启用。使用默认官方源时，无需添加下方地址。

**可选：使用自建插件源**

如需从 GitLab 下载正式版或使用 Nightly，请先备份配置和认证目录。将以下示例合并到现有配置，重启 CPA 后在商店中安装。示例使用 Stable，其他通道地址见下表。

```yaml
plugins:
  enabled: true
  store-sources:
    - https://cpa.registry.soraharu.com/registry.json
```

<details>
<summary>手动安装</summary>

从页首发布链接下载与 CPA 主机系统和架构匹配的 ZIP。按下载来源核对同版本的 SHA256：GitHub 提供 `checksums.txt`，GitLab 提供 `SHA256SUMS`。仅将解压后的动态库放入对应插件目录，例如
`plugins/linux/amd64/provider-vercel-token-pass.so`（macOS 为 `.dylib`，Windows 为 `.dll`）。合并以下配置并重启 CPA：

```yaml
plugins:
  enabled: true
  configs:
    provider-vercel-token-pass:
      enabled: true
```

</details>

| 通道 | 平台 | 插件源 |
|---|---|---|
| 正式版 | Linux、macOS 12+、Windows，amd64 与 arm64 | `https://cpa.registry.soraharu.com/registry.json` |
| GitHub Releases | Linux、macOS 12+、Windows，amd64 与 arm64 | `https://cpa.registry.soraharu.com/github/registry.json` |
| Nightly | Linux amd64 | `https://cpa.registry.soraharu.com/nightly/registry.json` |

同一插件只选一个源。上例使用 GitLab 正式版；也可替换为 GitHub 源（通过 GitHub API 查询最新正式版，可能受速率限制）或 Nightly。Linux 包需要 glibc 2.17 及以上，不支持 Alpine 等 musl 系统。

### 2. 接入账号

1. 打开 [Vercel AI Gateway API Keys ↗](https://vercel.com/d?to=%2F%5Bteam%5D%2F%7E%2Fai-gateway%2Fapi-keys&title=AI+Gateway+API+Keys)，选择已订阅 Token Pass 的团队。创建专用密钥时勾选 [Restrict to Token Pass only](https://vercel.com/docs/ai-gateway/token-pass/models-and-routing)，也可使用 `vercel ai-gateway api-keys create --token-pass`。
2. 在 CPAMC 打开 **OAuth 登录 → Vercel Token Pass**，5 分钟内填写该 Key。该入口打开 CPA 表单，不向 Vercel 发起 OAuth。输入框旁的「管理 API Key」可再次打开团队密钥页。
3. 团队由 Key 决定。插件无法从 Key 字符串判断计费范围，普通 Key 可能产生额外费用。单独续期只会重新检查模型目录，不会轮换密钥；密钥失效时需手动更换。

在你控制的 HTTPS 接入页输入 **CPA 管理密钥原文**，不要填写配置中的 bcrypt 哈希。管理密钥用于验证 CPA 管理权限，不是服务商的 API Key；不要在服务商网站填写它。

如需使用「复制链接」，或 CPAMC 与 CPA 不在同一地址，请设置环境变量 `CPA_ORIGIN`，例如 `https://cpa.example.org`。
反向代理需转发 `/v0/resource/plugins/` 和 `/v8/management/`。修改环境变量后请重启 CPA。

账号类型为 `vercel-token-pass`。

### 3. 确认结果

账号会出现在**认证文件**中，可在此查看模型、设置别名和排除规则。在**额度管理**中刷新即可查看余额。

## 模型

- 不注册路由器模型和加速版本。目录中没有套餐模型时，不保存该 Key。
- 没有内置模型 ID，也没有备用名单。同一凭据的目录最多复用 5 分钟；过期后无法刷新时停止调用，不会使用未经确认的模型。
- 调用方传入的路由覆盖会被移除，不支持托管工具。实际计费请在 Vercel Observability 中核对。

## 额度

- Key 无权读取额度时显示 403 提示，而不是显示余额为零；接入和推理不受影响。
- 多个 Key 可能共享同一团队额度，请勿相加。
- 5 小时窗口或月度额度用尽时冷却该凭据，其他错误不会触发整个凭据的冷却。

## 安全

- 认证文件等同于账号访问权限。请限制认证文件和管理面板的访问，切勿提交、分享或写入日志。
- 不要分享登录链接。CPA 可从公网访问时，请使用 HTTPS。
- 管理密钥仅用于浏览器向 CPA 发起的管理请求，不会注入页面，也不会写入认证文件。
- 仅供本人或获准使用的团队内部使用，请勿转售或共享账号。
- 上游接口与条款可能变化，请确认你的使用方式符合平台规定。

## 开发

需要 Go 1.26.12、CGO 和 C 编译器。以 Linux 为例：

```sh
go test -race -mod=readonly ./...
mkdir -p dist
CGO_ENABLED=1 go build -mod=readonly -trimpath -buildmode=c-shared \
  -ldflags '-s -w -X main.version=0.1.0-dev' \
  -o dist/provider-vercel-token-pass.so .
```

| 触发 | 发布内容 |
|---|---|
| 推送 `main` | Linux amd64 Nightly，只保留最新一个 |
| `vX.Y.Z` 标签 | 在 GitLab 发布 6 个平台的正式包，核对标签后同步到 GitHub Releases |

两者都会刷新[插件注册表](https://gitlab.soraharu.com/XiaoXi/cpa-plugins-registry)，旧包的保留规则也见该仓库。

## 许可证

[MIT](LICENSE)。再分发时请保留 [NOTICE](NOTICE)。服务商名称与图标仅用于标识。
