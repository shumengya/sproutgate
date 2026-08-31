# SproutGate 登录接入 Demo（Python Flask）

演示第三方业务如何用 **OAuth 2.0 Authorization Code + PKCE** 接入本地 SproutGate 统一登录。

```
浏览器 → Demo /login
      → SproutGate 前端 /authorize（登录 + 同意）
      → Demo /callback?code=...
      → Demo 服务端 POST /oauth/token
      → POST /api/auth/verify → 写入 Flask session
```

## 前置条件

1. **SproutGate 后端** `http://localhost:8080` 已启动  
2. **SproutGate 前端** `http://localhost:5173` 已启动  
3. 管理后台能进（Logo 连点五次等）

## 1. 注册 OAuth 客户端

管理后台 → **OAuth 客户端** → 新建：

| 字段 | 建议值 |
|------|--------|
| client_id | `demo-flask` |
| 名称 | Flask Demo |
| redirect_uris | **`http://127.0.0.1:5000/callback`**（一行，精确匹配） |
| 类型 | **机密**（会生成 secret）或 **公开**（无 secret，靠 PKCE） |

- 机密：复制一次性 `client_secret` 到 `.env`  
- 公开：`.env` 里 `SPROUTGATE_CLIENT_SECRET` 留空即可  

scopes 默认：`openid profile email offline_access`。

## 2. 安装并配置 Demo

```bash
cd demo
python -m venv .venv

# Windows
.venv\Scripts\activate
# macOS / Linux
# source .venv/bin/activate

pip install -r requirements.txt
copy env.example .env    # Windows；Linux/mac: cp env.example .env
```

编辑 `demo/.env`：

```env
SPROUTGATE_API=http://localhost:8080
SPROUTGATE_WEB=http://localhost:5173
SPROUTGATE_CLIENT_ID=demo-flask
SPROUTGATE_CLIENT_SECRET=你的secret或留空
DEMO_BASE=http://127.0.0.1:5000
```

> 请统一用 **`127.0.0.1`** 或统一用 **`localhost`**，与 redirect 登记一致（二者在 OAuth 里视为不同 URI）。

## 3. 启动

```bash
python app.py
```

浏览器打开：<http://127.0.0.1:5000>

1. 点 **使用 SproutGate 登录**  
2. 在统一登录页登录并同意  
3. 回到 Demo 首页，应显示 account / username  

## 路由说明

| 路径 | 作用 |
|------|------|
| `GET /` | 首页：登录按钮或用户信息 |
| `GET /login` | 生成 state + PKCE，302 到 `{WEB}/authorize` |
| `GET /callback` | 收 `code`，换 token，verify，写 session |
| `GET /profile` | 已登录：查看 verify / userinfo / 令牌摘要 |
| `GET /logout` | 清 session，并尝试 `/oauth/revoke` |
| `GET /health` | 配置自检 JSON |

## 关键代码位置（`app.py`）

| 函数 | 对应协议步骤 |
|------|----------------|
| `login()` | 拼 authorize URL（含 `code_challenge`） |
| `exchange_code()` | `POST /oauth/token` |
| `verify_access_token()` | `POST /api/auth/verify` |
| `fetch_userinfo()` | `GET /oauth/userinfo` |
| `revoke_token()` | `POST /oauth/revoke` |

## 常见问题

| 现象 | 处理 |
|------|------|
| `redirect_uri is not registered` | 后台 redirect 与 `DEMO_BASE/callback` 完全一致 |
| `invalid_client` | client_id / secret 错误，或公开/机密类型不一致 |
| `pkce verification failed` | 勿跳过 `/login` 直接打开 callback；勿清 cookie |
| `state 校验失败` | Flask session 依赖 cookie；请用同一 host（127.0.0.1） |
| 回调后仍未登录 | 看终端报错；确认 API CORS 与 8080 可达 |

## 协议文档

- [`docs/SproutGate-第三方应用API接入文档.md`](../docs/SproutGate-第三方应用API接入文档.md)  
- [`docs/oauth2-oidc-authorization-code.md`](../docs/oauth2-oidc-authorization-code.md)  
