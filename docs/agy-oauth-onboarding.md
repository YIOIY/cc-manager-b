# AGY 授权录入

实现日期：2026-12-12。本功能在现有 Claude 上号器上并行接入 AGY（Google Antigravity）厂商：浏览器 Google OAuth → 服务端换码 → 密封凭据 → 队列推送 `/openapi/agy/accounts`。

## P0 验收记录

| 项目 | 状态 | 依据 |
| --- | --- | --- |
| Authorize / Token 端点 | 已确认 | `accounts.google.com/o/oauth2/v2/auth`、`oauth2.googleapis.com/token` |
| Redirect URI | 已确认（官方 CLI） | `https://antigravity.google/oauth-callback`（GitHub issue #43、agy-auth internals、官方远程 SSH 流程：回调页展示可复制授权码） |
| Client ID | 公开 Client，可环境变量覆盖 | `1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com`；`CC_MANAGER_AGY_OAUTH_CLIENT_ID` |
| Client Secret | **不入库** | 仅环境变量 `CC_MANAGER_AGY_OAUTH_CLIENT_SECRET`（或 `ANTIGRAVITY_OAUTH_CLIENT_SECRET`）；未配置则无法 exchange |
| Scopes | 已按官方 CLI 对齐 | `openid`、`userinfo.email`、`userinfo.profile`、`cloud-platform`、`cclog`、`experimentsandconfigs`、`aicode` |
| PKCE | 已确认 | S256、`access_type=offline`、`prompt=consent` |
| 目标 auth_json | 已锁定（用户样例） | 见下；含 `unified: true` |
| 供应商 POST | 契约已记录；联调待真实 Token | `POST /supplier-account/api/openapi/agy/accounts`；`proxy_url` 顶层；fixture 覆盖 payload 形状 |
| 套餐枚举 | 按供应商文档 | `agy/pro`、`agy/ultra-20x`、`agy/ultra-5x` |
| 地区白名单 | 复用现有 `supportedRegisterLocations` | 与供应商 AGY 文档一致的国家码集合 |

未完成项：真实 Google 账号换码、真实供应商 2xx。本地用 HTTPS fixture 覆盖交换与推送形状。

## 目标 auth_json

```json
{
  "auth_method": "consumer",
  "unified": true,
  "id_token_email": "<google-email>",
  "token": {
    "access_token": "<at>",
    "token_type": "Bearer",
    "refresh_token": "<rt>",
    "expiry": "<RFC3339>"
  }
}
```

`proxy_url` 不写入 auth_json；worker 推送时放在请求体顶层。

## 与 Claude 的差异

| 项 | Claude | AGY |
| --- | --- | --- |
| OAuth 路由 | `/claude-oauth/sessions` | `/agy-oauth/sessions` |
| exchange 响应 | 含完整 auth_json | **仅摘要**（邮箱、expiry、session id） |
| 交付密码 | 必填 | 不要求 |
| Device ID | 必填 | 不要求 |
| 上游路径 | `/openapi/claude/accounts` | `/openapi/agy/accounts` |
| 代理 | `auth_json.proxy_url` | 请求体顶层 `proxy_url` |

## API

| 方法/路径 | 说明 |
| --- | --- |
| `POST /api/v1/agy-oauth/sessions` | 生成授权链接；建议带 `proxy_id`（交付强制池代理） |
| `POST /api/v1/agy-oauth/sessions/{id}/exchange` | 粘贴 code 或回调 URL；成功返回摘要 |
| `DELETE /api/v1/agy-oauth/sessions/{id}` | 取消会话 |
| `POST /api/v1/accounts/onboard` | `vendor=agy` + `oauth_session_id`；凭据由写保护从会话注入 |

## 配置

```bash
export CC_MANAGER_AGY_OAUTH_CLIENT_SECRET='...'   # required for exchange
# optional:
export CC_MANAGER_AGY_OAUTH_CLIENT_ID='...'
```
