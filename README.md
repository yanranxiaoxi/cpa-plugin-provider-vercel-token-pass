[English](./README.md) | [简体中文](./README.zh-Hans.md)

# Vercel Token Pass Provider

[GitHub Releases](https://github.com/yanranxiaoxi/cpa-plugin-provider-vercel-token-pass/releases) · [GitLab Releases](https://gitlab.soraharu.com/XiaoXi/cpa-plugin-provider-vercel-token-pass/-/releases)

A native [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) (CPA) v8 plugin that connects
[Vercel Token Pass](https://vercel.com/docs/ai-gateway/token-pass) with an AI Gateway API key.
Only models included in the pass are registered.

This is an unofficial plugin, not affiliated with Vercel.

## Features

| Feature | Details |
|---|---|
| **Pass models only** | Models without the `token_pass` flag are never registered, and routing is locked to `token-pass` |
| **Live model catalogue** | Read from Vercel for each key, with no built-in list |
| **Quota** | Pass balance, 5-hour window, monthly grant and reset, and the separate regular balance |
| **Protocol** | Native Chat Completions and Responses, SSE and function tools; CPA converts other protocols |

## Quick start

You need CPA v8 with plugin support and its management panel, CPAMC.

### 1. Install

**Recommended: install from the official plugin store**

In CPAMC, search the [official plugin store](https://github.com/router-for-me/CLIProxyAPI-Plugins-Store) for **Vercel Token Pass Provider**. Check that the author is **XiaoXi** and the plugin ID is `provider-vercel-token-pass`, then install and enable it. If you use the default store, skip the registry configuration below.

**Alternative: use a custom registry**

For GitLab downloads or Nightly builds, back up your configuration and credentials, merge the example below into your existing configuration, then restart CPA and install from the store. The example uses Stable. See the table below for other channels.

```yaml
plugins:
  enabled: true
  store-sources:
    - https://cpa.registry.soraharu.com/registry.json
```

<details>
<summary>Install manually</summary>

Download the ZIP for the CPA host OS and architecture from either release page above. Verify its SHA256 against `checksums.txt` on GitHub or `SHA256SUMS` on GitLab for that release. Extract only the library into the matching plugin directory, for example
`plugins/linux/amd64/provider-vercel-token-pass.so` (`.dylib` on macOS,
`.dll` on Windows). Merge this into your config and restart CPA:

```yaml
plugins:
  enabled: true
  configs:
    provider-vercel-token-pass:
      enabled: true
```

</details>

| Channel | Platforms | Registry |
|---|---|---|
| Stable | Linux, macOS 12+, Windows; amd64 and arm64 | `https://cpa.registry.soraharu.com/registry.json` |
| GitHub Releases | Linux, macOS 12+, Windows; amd64 and arm64 | `https://cpa.registry.soraharu.com/github/registry.json` |
| Nightly | Linux amd64 | `https://cpa.registry.soraharu.com/nightly/registry.json` |

Use one source for this plugin. To switch from the GitLab stable example, replace its URL with the GitHub or Nightly URL. The GitHub source resolves the latest stable release and is subject to GitHub API rate limits. Linux builds need glibc 2.17 or later, so Alpine and other musl systems are not supported.

### 2. Connect an account

1. Open [Vercel AI Gateway API Keys ↗](https://vercel.com/d?to=%2F%5Bteam%5D%2F%7E%2Fai-gateway%2Fapi-keys&title=AI+Gateway+API+Keys) for the team subscribed to Token Pass. Create a dedicated key with [Restrict to Token Pass only](https://vercel.com/docs/ai-gateway/token-pass/models-and-routing) selected, or run `vercel ai-gateway api-keys create --token-pass`.
2. In CPAMC, open **OAuth Login → Vercel Token Pass** and enter the key within 5 minutes. This is a CPA form, not Vercel OAuth. The **Manage API Key** link beside the input reopens the team’s keys page.
3. The key determines the team. The plugin cannot infer billing scope from its text, so a regular key may incur charges. Individual refresh checks the catalogue; it does not rotate the key. Replace revoked keys manually.

On your own HTTPS form, enter the **original CPA management key**, not the bcrypt hash from the config. It authenticates requests to CPA, not to the provider. Never enter it on the provider’s website.

Copying the link, or running CPAMC and CPA at different addresses, requires the `CPA_ORIGIN` environment
variable, for example `https://cpa.example.org`. A reverse proxy must forward `/v0/resource/plugins/` and
`/v8/management/`. Restart CPA after changing environment variables.

The account type is `vercel-token-pass`.

### 3. Check the result

The account appears under **Auth Files**, where you can view its models and set aliases or exclusions.
Refresh **Quota Management** to see the balance.

## Models

- Router models and fast variants are excluded. If the catalogue has no pass models, the key is not saved.
- There are no built-in model IDs and no fallback list. The same credential reuses its catalogue for up to 5 minutes; if it cannot be refreshed after that, calls stop rather than use an unchecked model.
- Caller-supplied routing overrides are removed, and hosted tools are not supported. Confirm actual charges in Vercel Observability.

## Quota

- If the key may not read credits, the plugin shows a 403 notice instead of a zero balance. Sign-in and inference still work.
- Several keys may share one team's quota, so do not add them up.
- A used-up 5-hour window or monthly allowance cools down the credential. Other errors do not.

## Security

- Credential files grant access to your account. Restrict who can read them and the management panel, and never commit, share or log them.
- Do not share sign-in links. Use HTTPS when CPA is reachable from a public network.
- The management key is used only for requests from your browser to CPA. It is not embedded in the page or saved in the credential file.
- For your own or your team's permitted use only. Do not resell access or share accounts.
- Upstream APIs and terms may change. Make sure your use is permitted.

## Development

Requires Go 1.26.12, CGO and a C compiler. On Linux:

```sh
go test -race -mod=readonly ./...
mkdir -p dist
CGO_ENABLED=1 go build -mod=readonly -trimpath -buildmode=c-shared \
  -ldflags '-s -w -X main.version=0.1.0-dev' \
  -o dist/provider-vercel-token-pass.so .
```

| Trigger | Published |
|---|---|
| Push to `main` | Nightly for Linux amd64; only the latest is kept |
| `vX.Y.Z` tag | Six platform ZIPs on GitLab, mirrored to GitHub Releases after tag verification |

Both refresh the [plugin registry](https://gitlab.soraharu.com/XiaoXi/cpa-plugins-registry), which also documents how
long older packages are kept.

## Licence

[MIT](LICENSE). Redistributions must keep [NOTICE](NOTICE). The provider's name and icon are used for identification only.
