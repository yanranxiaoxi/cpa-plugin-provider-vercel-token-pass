# Vercel Token Pass Provider

账号类型 `vercel-token-pass`。**仅使用 AI Gateway API Key，建议使用 Token Pass 专属 Key**，创建时选择 [Restrict to Token Pass only](https://vercel.com/docs/ai-gateway/token-pass/models-and-routing)，或 `vercel ai-gateway api-keys create --token-pass`。不要粘贴普通 Key：无法仅凭字符串确认其计费范围。

## API Key 接入

从 CPAMC 的「OAuth 登录 → Vercel Token Pass」进入。这只是 CPA 的插件凭据入口，不向 Vercel 发起 OAuth。无需 Client ID、Team ID、浏览器回调或刷新令牌；团队由 Key 决定。旧设备授权文件请重新接入。已有手动 Key 文件可继续使用。密钥失效后需手动更换。

接入时分别验证目录和额度。目录没有套餐模型时不保存，不将普通 Gateway 模型当作套餐模型。若已有套餐模型但两条额度接口均拒绝访问，则显示 403 提示，仍允许接入；额度管理可独立重试，不把无权限当作余额为零，不影响推理。

## 模型与费用

采用 [fx](https://github.com/vercel-labs/fx) 团队目录 `/coding-agent/v1/models` 和额度 `/coding-agent/v1/credits`，404/405 时尝试对应 `/v1` 接口，额度请求遇到 403 也会尝试官方 `/v1/credits`。只接受 `token_pass` 为布尔真且非加速、非路由器的对话模型。未返回标记时不注册任何普通 Gateway 模型，手动接入会提示失败。支持原生 Chat Completions 和 Responses、SSE、函数工具；其他入口依赖 CPA 转换。锁定 `providerOptions.gateway.only` 为 `token-pass`，去除调用方路由覆盖，不支持托管工具。真实计费仍须在 Vercel Observability 核验。

显示套餐剩余、可用时的 5 小时窗口、月度授予与重置，以及独立普通余额；缺少 granted 不猜总量，窗口为空不猜套餐等级。明确的套餐窗口/月度耗尽按凭据级冷却，其他错误不做整团队封禁。不同凭据可能共享同一团队额度，不得相加。遵守 [套餐条款](https://vercel.com/docs/ai-gateway/token-pass)。

## 安装和构建

将预览包内的动态库放在 CPA 的 `plugins/linux/amd64/`（Linux glibc x86_64），合并以下配置并重启 CPA，再从 CPAMC 的 OAuth 登录页接入：

```yaml
plugins:
  enabled: true
  configs:
    provider-vercel-token-pass:
      enabled: true
```

非官方 CPA v8 原生插件。仅在本人或允许使用的团队内部部署，不对外转售、共享账号或规避平台限制。使用 HTTPS，限制管理端和认证目录权限，不要公开认证文件、登录链接或记录请求正文。密钥模式通过一次性接入页输入 CPA 管理密钥和平台 Key，管理密钥仅供浏览器发起本次管理请求，不注入页面、不写入认证文件。可选 `CPA_ORIGIN`（如 `https://cpa.example.org`）用于复制链接或跨地址部署。反代需转发 `/v0/resource/plugins/`、`/v8/management/`。修改环境变量后重启 CPA。

没有内置模型 ID、离线候选或公共全量回退。目录由 CPA 在加载/刷新凭据时获取；短时间内同一凭据的重复查询合并（30 秒）。执行前按上游原始 ID 检查同凭据目录，最多复用 5 分钟，过期无法刷新则停止调用。这不是后台自动发布新模型的定时器。别名和排除规则由 CPA 维护。只返回模型列表不代表账号成功推理。冷却由 CPA 调度器执行，实际行为依赖宿主版本及禁用冷却等选项。

Go 1.26.12、CGO 和 C 编译器：

```sh
go test -race -mod=readonly ./...
mkdir -p dist
CGO_ENABLED=1 go build -mod=readonly -trimpath -buildmode=c-shared -ldflags '-s -w -X main.version=0.2.0-dev' -o dist/provider-vercel-token-pass.so .
```

GitLab CI 使用 linux、docker 标签，main 构建 Linux amd64 Nightly，tag 构建 Linux、macOS 和 Windows × amd64/arm64；发布后触发统一注册表。预览包尚未发布远端。MIT，保留 LICENSE 和 NOTICE。
