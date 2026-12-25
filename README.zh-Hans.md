[English](./README.md) | [简体中文](#)

# Vercel Token Pass Provider

[CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI)（CPA）v8 原生插件，通过 AI Gateway API Key 接入
[Vercel Token Pass](https://vercel.com/docs/ai-gateway/token-pass)，只注册套餐内的模型。

本项目为非官方插件，与 Vercel 无隶属关系。

## 特性

| | |
|---|---|
| **仅限套餐模型** | 没有 `token_pass` 标记的模型不会注册，路由锁定为 `token-pass` |
| **动态模型目录** | 按 Key 从 Vercel 读取，没有内置名单 |
| **额度** | 显示套餐剩余、5 小时窗口、月度授予与重置，以及独立的普通余额 |
| **协议** | 原生支持 Chat Completions、Responses、SSE 和函数工具，其他协议由 CPA 转换 |

## 快速开始

需要支持插件的 CPA v8 及其管理面板 CPAMC。

### 1. 安装

在 CPA 配置中加入插件源，然后在插件商店安装并启用 `provider-vercel-token-pass`：

```yaml
plugins:
  enabled: true
  store-sources:
    - https://cpa.registry.soraharu.com/registry.json
```

<details>
<summary>手动安装</summary>

从 [Releases](https://gitlab.soraharu.com/XiaoXi/cpa-plugin-provider-vercel-token-pass/-/releases) 下载对应平台的安装包，将动态库放入相应的插件目录，例如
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
| Nightly | Linux amd64 | `https://cpa.registry.soraharu.com/nightly/registry.json` |

两个通道请二选一。Linux 包需要 glibc 2.17 及以上，不支持 Alpine 等 musl 系统。

### 2. 接入账号

创建 Key 时选择 [Restrict to Token Pass only](https://vercel.com/docs/ai-gateway/token-pass/models-and-routing)，
或运行 `vercel ai-gateway api-keys create --token-pass`。请勿使用普通 Key：插件无法从字符串判断其计费范围。

在 CPAMC 打开 **OAuth 登录 → Vercel Token Pass**，并在 5 分钟内填写 Key。打开的是由你自己的 CPA 提供的接入页，不会向 Vercel 发起 OAuth。
团队由 Key 决定，Key 失效后需要手动更换。

接入页需要填写 CPA 管理密钥明文，因为配置文件中只保存了 bcrypt 密文。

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
- 管理密钥仅供浏览器发起本次请求，不会注入页面，也不会写入认证文件。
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
| `vX.Y.Z` 标签 | 6 个平台的正式包，并创建 GitLab Release |

两者都会刷新[插件注册表](https://gitlab.soraharu.com/XiaoXi/cpa-plugins-registry)，旧包的保留规则也见该仓库。

## 许可证

[MIT](LICENSE)。再分发时请保留 [NOTICE](NOTICE)。服务商名称与图标仅用于标识。
