# OAuth 2.0 Authorization Code + OIDC（协议速查）

> 给实现与 AI 的**短规格**。完整对接步骤、校验、业务 API 见仓库根目录  
> [`SproutGate-第三方应用API接入文档.md`](../SproutGate-第三方应用API接入文档.md)。

---

## 元数据

```yaml
as_role: authorization_server + openid_provider
response_type: code
pkce: S256
token_endpoint_auth:
  - client_secret_post
  - client_secret_basic
  - none  # public + PKCE
signing: RS256
access_token: JWT
id_token: JWT when openid in scope
refresh: opaque when offline_access
removed:
  - POST /api/auth/login
  - hash fragment token delivery
```

---

## 端点

| 用途 | Method | Path |
|------|--------|------|
| Discovery | GET | `/.well-known/openid-configuration` |
| JWKS | GET | `/.well-known/jwks.json` |
| 交互登录 → session | POST | `/oauth/login` |
| 授权 | GET, POST | `/oauth/authorize` |
| 令牌 | POST | `/oauth/token` |
| UserInfo | GET | `/oauth/userinfo` |
| 撤销 | POST | `/oauth/revoke` |
| 兼容校验 | POST | `/api/auth/verify` |

`/api/oauth/*` 为上述 `/oauth/*` 的别名。

---

## 授权请求（浏览器）

```
GET {WEB}/authorize
  ?response_type=code
  &client_id=REQUIRED
  &redirect_uri=REQUIRED_REGISTERED
  &scope=openid+profile+email+offline_access
  &state=RECOMMENDED
  &code_challenge=REQUIRED_IF_PUBLIC
  &code_challenge_method=S256
  &nonce=OPTIONAL
```

成功回跳：`{redirect_uri}?code=...&state=...`  
拒绝回跳：`{redirect_uri}?error=access_denied&error_description=...&state=...`

---

## Token 请求

```http
POST /oauth/token
Content-Type: application/x-www-form-urlencoded

grant_type=authorization_code
&code=...
&redirect_uri=...
&client_id=...
&code_verifier=...      # public
&client_secret=...      # confidential
```

成功：

```json
{
  "access_token": "...",
  "token_type": "Bearer",
  "expires_in": 7200,
  "scope": "openid profile email offline_access",
  "refresh_token": "...",
  "id_token": "..."
}
```

刷新：`grant_type=refresh_token` + `refresh_token` + `client_id`（+ secret）。

---

## 两种 JWT 勿混用

| 名称 | 来源 | token_use | 用途 |
|------|------|-----------|------|
| sessionToken | `POST /oauth/login` | `session` | 仅 authorize |
| access_token | `POST /oauth/token` | `access` | API Bearer / verify |

---

## 客户端注册

- 管理 UI：**OAuth 客户端**
- Admin API：`/api/admin/oauth-clients`
- 预置：`sproutgate-web`（首方门户，公开 + PKCE）
- `redirect_uris`：**精确匹配**

---

## 环境变量

| 变量 | 作用 |
|------|------|
| `PUBLIC_API_BASE` | issuer + 端点绝对 URL |
| `PUBLIC_WEB_BASE` | 未登录 authorize → 前端 |

```
PUBLIC_API_BASE=http://localhost:8080
PUBLIC_WEB_BASE=http://localhost:5173
```

---

## 旧版迁移

| 旧 | 新 |
|----|-----|
| 密码 API 直接 JWT | session → code → token |
| `#token=` | `?code=` |
| 未注册 client_id | 必须注册 |
| HS256 only | RS256 + JWKS |
