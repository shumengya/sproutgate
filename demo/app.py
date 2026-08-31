"""
SproutGate OAuth2 Authorization Code 接入 Demo（Flask）

流程：
  1. /login  → 生成 state + PKCE，跳转统一登录前端 /authorize
  2. 用户在 SproutGate 登录并同意
  3. /callback ← 带回 ?code=&state= ，服务端 POST /oauth/token 换 token
  4. 调用 POST /api/auth/verify 拿到用户，写入 Flask session
  5. / 展示登录态；/logout 清除会话（可选 revoke refresh）

依赖：本机已启动 sproutgate-backend (8080) 与 sproutgate-frontend (5173)，
并在管理后台注册 OAuth 客户端（见 README.md）。
"""

from __future__ import annotations

import base64
import hashlib
import os
import secrets
from functools import wraps
from urllib.parse import urlencode

import requests
from dotenv import load_dotenv
from flask import (
    Flask,
    redirect,
    render_template_string,
    request,
    session,
    url_for,
)

load_dotenv()

app = Flask(__name__)
app.secret_key = os.getenv("FLASK_SECRET_KEY", "dev-only-change-me")

API = os.getenv("SPROUTGATE_API", "http://localhost:8080").rstrip("/")
WEB = os.getenv("SPROUTGATE_WEB", "http://localhost:5173").rstrip("/")
CLIENT_ID = os.getenv("SPROUTGATE_CLIENT_ID", "demo-flask").strip()
CLIENT_SECRET = os.getenv("SPROUTGATE_CLIENT_SECRET", "").strip()
DEMO_BASE = os.getenv("DEMO_BASE", "http://127.0.0.1:5000").rstrip("/")
SCOPE = os.getenv("SPROUTGATE_SCOPE", "openid profile email offline_access").strip()
REDIRECT_URI = f"{DEMO_BASE}/callback"


# ─── PKCE / state ────────────────────────────────────────────────────────────

def _b64url(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def new_code_verifier() -> str:
    # RFC 7636: 43–128 字符
    return _b64url(secrets.token_bytes(32))


def code_challenge_s256(verifier: str) -> str:
    digest = hashlib.sha256(verifier.encode("ascii")).digest()
    return _b64url(digest)


# ─── SproutGate HTTP ─────────────────────────────────────────────────────────

def exchange_code(code: str, code_verifier: str) -> dict:
    data = {
        "grant_type": "authorization_code",
        "code": code,
        "redirect_uri": REDIRECT_URI,
        "client_id": CLIENT_ID,
        "code_verifier": code_verifier,
    }
    if CLIENT_SECRET:
        data["client_secret"] = CLIENT_SECRET
    r = requests.post(
        f"{API}/oauth/token",
        data=data,
        headers={"Content-Type": "application/x-www-form-urlencoded"},
        timeout=20,
    )
    body = r.json() if r.content else {}
    if not r.ok:
        desc = body.get("error_description") or body.get("error") or r.text
        raise RuntimeError(f"token 失败 HTTP {r.status_code}: {desc}")
    return body


def verify_access_token(access_token: str) -> dict:
    r = requests.post(
        f"{API}/api/auth/verify",
        json={"token": access_token},
        headers={
            "Content-Type": "application/json",
            "X-Auth-Client": CLIENT_ID,
            "X-Auth-Client-Name": "Flask Demo",
        },
        timeout=20,
    )
    body = r.json() if r.content else {}
    if not r.ok or not body.get("valid"):
        err = body.get("error") or body.get("error_description") or r.text
        raise RuntimeError(f"verify 失败 HTTP {r.status_code}: {err}")
    return body.get("user") or {}


def fetch_userinfo(access_token: str) -> dict:
    r = requests.get(
        f"{API}/oauth/userinfo",
        headers={"Authorization": f"Bearer {access_token}"},
        timeout=20,
    )
    if not r.ok:
        return {}
    return r.json() if r.content else {}


def revoke_token(token: str) -> None:
    if not token:
        return
    data = {"token": token, "client_id": CLIENT_ID}
    if CLIENT_SECRET:
        data["client_secret"] = CLIENT_SECRET
    try:
        requests.post(
            f"{API}/oauth/revoke",
            data=data,
            headers={"Content-Type": "application/x-www-form-urlencoded"},
            timeout=10,
        )
    except requests.RequestException:
        pass


# ─── 登录保护 ────────────────────────────────────────────────────────────────

def login_required(view):
    @wraps(view)
    def wrapped(*args, **kwargs):
        if not session.get("access_token"):
            return redirect(url_for("index"))
        return view(*args, **kwargs)

    return wrapped


# ─── 页面模板 ────────────────────────────────────────────────────────────────

LAYOUT = """
<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>SproutGate Flask Demo</title>
  <style>
    :root {
      --bg: #0f1419;
      --card: #1a2332;
      --text: #e7ecf3;
      --muted: #8b9bb4;
      --accent: #3d9a6a;
      --accent-h: #4cb87d;
      --danger: #c45c5c;
      --border: #2a3548;
      --mono: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0; min-height: 100vh;
      font-family: "Segoe UI", system-ui, sans-serif;
      background: radial-gradient(1200px 600px at 10% -10%, #1a3a2a 0%, transparent 50%),
                  radial-gradient(900px 500px at 100% 0%, #1a2840 0%, transparent 45%),
                  var(--bg);
      color: var(--text);
      line-height: 1.55;
    }
    .wrap { max-width: 720px; margin: 0 auto; padding: 2.5rem 1.25rem 4rem; }
    h1 { font-size: 1.55rem; font-weight: 650; margin: 0 0 0.35rem; letter-spacing: -0.02em; }
    .sub { color: var(--muted); margin: 0 0 1.75rem; font-size: 0.95rem; }
    .card {
      background: var(--card);
      border: 1px solid var(--border);
      border-radius: 14px;
      padding: 1.35rem 1.4rem;
      margin-bottom: 1rem;
      box-shadow: 0 12px 40px rgba(0,0,0,.25);
    }
    .card h2 { font-size: 1rem; margin: 0 0 0.85rem; color: var(--muted); font-weight: 600; text-transform: uppercase; letter-spacing: .04em; }
    .row { display: flex; flex-wrap: wrap; gap: 0.65rem; align-items: center; }
    a.btn, button.btn {
      display: inline-flex; align-items: center; gap: .4rem;
      padding: 0.65rem 1.15rem; border-radius: 10px; border: none;
      font-size: 0.95rem; font-weight: 600; cursor: pointer; text-decoration: none;
      background: var(--accent); color: #fff;
    }
    a.btn:hover, button.btn:hover { background: var(--accent-h); }
    a.btn.ghost, button.btn.ghost {
      background: transparent; color: var(--text);
      border: 1px solid var(--border);
    }
    a.btn.ghost:hover { border-color: var(--muted); }
    a.btn.danger { background: var(--danger); }
    .err {
      background: rgba(196,92,92,.15); border: 1px solid rgba(196,92,92,.4);
      color: #f0b4b4; padding: .85rem 1rem; border-radius: 10px; margin-bottom: 1rem;
    }
    .ok {
      background: rgba(61,154,106,.12); border: 1px solid rgba(61,154,106,.35);
      color: #a8e0c4; padding: .85rem 1rem; border-radius: 10px; margin-bottom: 1rem;
    }
    dl { margin: 0; display: grid; grid-template-columns: 8.5rem 1fr; gap: .45rem .75rem; font-size: .92rem; }
    dt { color: var(--muted); }
    dd { margin: 0; word-break: break-all; font-family: var(--mono); font-size: .85rem; }
    pre {
      margin: 0; padding: 1rem; overflow: auto; max-height: 280px;
      background: #0c1018; border-radius: 10px; border: 1px solid var(--border);
      font-family: var(--mono); font-size: .78rem; color: #c5d0e0;
    }
    .meta { font-size: .8rem; color: var(--muted); margin-top: 1.5rem; }
    .meta code { font-family: var(--mono); background: #0c1018; padding: .1rem .35rem; border-radius: 4px; }
    .pill {
      display: inline-block; font-size: .75rem; padding: .2rem .55rem; border-radius: 999px;
      background: rgba(61,154,106,.2); color: #8fd4b0; border: 1px solid rgba(61,154,106,.35);
    }
  </style>
</head>
<body>
  <div class="wrap">
    <h1>SproutGate · Flask 登录 Demo</h1>
    <p class="sub">OAuth 2.0 Authorization Code + PKCE · 本地对接示例</p>
    {% if error %}<div class="err">{{ error }}</div>{% endif %}
    {% if message %}<div class="ok">{{ message }}</div>{% endif %}
    {{ body|safe }}
    <p class="meta">
      API <code>{{ api }}</code> · WEB <code>{{ web }}</code> · client_id <code>{{ client_id }}</code><br/>
      redirect_uri <code>{{ redirect_uri }}</code>
    </p>
  </div>
</body>
</html>
"""


def page(body: str, error: str = "", message: str = "") -> str:
    return render_template_string(
        LAYOUT,
        body=body,
        error=error,
        message=message,
        api=API,
        web=WEB,
        client_id=CLIENT_ID,
        redirect_uri=REDIRECT_URI,
    )


# ─── 路由 ───────────────────────────────────────────────────────────────────

@app.get("/")
def index():
    user = session.get("user")
    if user:
        body = f"""
        <div class="card">
          <h2>已登录</h2>
          <p><span class="pill">session 有效</span></p>
          <dl style="margin-top:1rem">
            <dt>account</dt><dd>{user.get("account", "—")}</dd>
            <dt>username</dt><dd>{user.get("username") or "—"}</dd>
            <dt>email</dt><dd>{user.get("email") or "—"}</dd>
          </dl>
          <div class="row" style="margin-top:1.25rem">
            <a class="btn" href="{url_for("profile")}">查看完整资料 / token</a>
            <a class="btn danger" href="{url_for("logout")}">退出</a>
          </div>
        </div>
        """
        return page(body)

    missing = []
    if not CLIENT_ID:
        missing.append("SPROUTGATE_CLIENT_ID")
    # secret 可选：公开客户端仅用 PKCE；机密客户端需要 secret
    tip = ""
    if not CLIENT_SECRET:
        tip = (
            "<p style='color:var(--muted);font-size:.9rem'>"
            "当前未配置 <code>SPROUTGATE_CLIENT_SECRET</code>：请将 OAuth 客户端设为"
            "<strong>公开客户端</strong>，或在 .env 中填入机密 secret。"
            "</p>"
        )

    body = f"""
    <div class="card">
      <h2>未登录</h2>
      <p>点击下方按钮，跳转到 SproutGate 统一登录页完成授权（Authorization Code）。</p>
      {tip}
      <div class="row" style="margin-top:1.1rem">
        <a class="btn" href="{url_for("login")}">使用 SproutGate 登录</a>
      </div>
    </div>
    <div class="card">
      <h2>接入步骤（本地）</h2>
      <ol style="margin:0;padding-left:1.2rem;color:var(--muted);font-size:.92rem">
        <li>启动后端 <code>:8080</code> 与前端 <code>:5173</code></li>
        <li>管理后台 → OAuth 客户端 → 创建 <code>{CLIENT_ID or "demo-flask"}</code></li>
        <li>redirect_uri 填 <code>{REDIRECT_URI}</code></li>
        <li>把 client_id / secret 写入 <code>demo/.env</code></li>
        <li>本页点登录 → 同意 → 回到本 Demo</li>
      </ol>
    </div>
    """
    err = ""
    if missing:
        err = "缺少配置: " + ", ".join(missing)
    return page(body, error=err)


@app.get("/login")
def login():
    if not CLIENT_ID:
        return page(
            f'<div class="card"><a class="btn ghost" href="{url_for("index")}">返回</a></div>',
            error="请配置 SPROUTGATE_CLIENT_ID",
        )

    state = secrets.token_urlsafe(24)
    verifier = new_code_verifier()
    challenge = code_challenge_s256(verifier)
    nonce = secrets.token_urlsafe(16)

    session["oauth_state"] = state
    session["oauth_verifier"] = verifier
    session["oauth_nonce"] = nonce

    params = {
        "response_type": "code",
        "client_id": CLIENT_ID,
        "redirect_uri": REDIRECT_URI,
        "scope": SCOPE,
        "state": state,
        "nonce": nonce,
        "code_challenge": challenge,
        "code_challenge_method": "S256",
        "client_name": "Flask Demo",
    }
    # 走统一登录前端授权页（用户可见同意 UI）
    url = f"{WEB}/authorize?{urlencode(params)}"
    return redirect(url)


@app.get("/callback")
def callback():
    err = request.args.get("error")
    if err:
        desc = request.args.get("error_description") or err
        session.pop("oauth_state", None)
        session.pop("oauth_verifier", None)
        return page(
            f'<div class="card"><a class="btn ghost" href="{url_for("index")}">返回首页</a></div>',
            error=f"授权被拒绝或失败：{desc}",
        )

    code = request.args.get("code")
    state = request.args.get("state")
    expected_state = session.pop("oauth_state", None)
    verifier = session.pop("oauth_verifier", None)

    if not code:
        return page(
            f'<div class="card"><a class="btn ghost" href="{url_for("index")}">返回</a></div>',
            error="回调缺少 code",
        )
    if not expected_state or state != expected_state:
        return page(
            f'<div class="card"><a class="btn ghost" href="{url_for("index")}">返回</a></div>',
            error="state 校验失败（可能是 CSRF 或 session 丢失）",
        )
    if not verifier:
        return page(
            f'<div class="card"><a class="btn ghost" href="{url_for("index")}">返回</a></div>',
            error="缺少 PKCE verifier，请重新从 /login 开始",
        )

    try:
        token = exchange_code(code, verifier)
        access = token.get("access_token")
        if not access:
            raise RuntimeError("token 响应无 access_token")
        user = verify_access_token(access)
        userinfo = fetch_userinfo(access)
    except Exception as e:  # noqa: BLE001 — demo 展示错误即可
        return page(
            f'<div class="card"><a class="btn ghost" href="{url_for("index")}">返回</a></div>',
            error=str(e),
        )

    session["access_token"] = access
    session["refresh_token"] = token.get("refresh_token") or ""
    session["id_token"] = token.get("id_token") or ""
    session["token_raw"] = {
        "token_type": token.get("token_type"),
        "expires_in": token.get("expires_in"),
        "scope": token.get("scope"),
        # 不把完整 access 塞进模板；profile 页再读 session
    }
    session["user"] = user
    session["userinfo"] = userinfo
    return redirect(url_for("index", _external=False) + "?ok=1")


@app.get("/profile")
@login_required
def profile():
    import json

    user = session.get("user") or {}
    userinfo = session.get("userinfo") or {}
    meta = session.get("token_raw") or {}
    access = session.get("access_token") or ""
    refresh = session.get("refresh_token") or ""
    id_token = session.get("id_token") or ""

    def mask(t: str, head: int = 18) -> str:
        if not t:
            return "—"
        if len(t) <= head + 8:
            return t[:4] + "…"
        return t[:head] + "…" + t[-6:]

    body = f"""
    <div class="card">
      <h2>verify 用户</h2>
      <pre>{json.dumps(user, ensure_ascii=False, indent=2)}</pre>
    </div>
    <div class="card">
      <h2>userinfo</h2>
      <pre>{json.dumps(userinfo, ensure_ascii=False, indent=2)}</pre>
    </div>
    <div class="card">
      <h2>令牌摘要</h2>
      <dl>
        <dt>token_type</dt><dd>{meta.get("token_type") or "—"}</dd>
        <dt>expires_in</dt><dd>{meta.get("expires_in") if meta.get("expires_in") is not None else "—"}</dd>
        <dt>scope</dt><dd>{meta.get("scope") or "—"}</dd>
        <dt>access_token</dt><dd>{mask(access)}</dd>
        <dt>refresh_token</dt><dd>{mask(refresh) if refresh else "（无，需 offline_access）"}</dd>
        <dt>id_token</dt><dd>{mask(id_token) if id_token else "（无）"}</dd>
      </dl>
      <div class="row" style="margin-top:1rem">
        <a class="btn ghost" href="{url_for("index")}">返回</a>
        <a class="btn danger" href="{url_for("logout")}">退出</a>
      </div>
    </div>
    """
    return page(body)


@app.get("/logout")
def logout():
    revoke_token(session.get("refresh_token") or "")
    revoke_token(session.get("access_token") or "")
    session.clear()
    return page(
        f"""
        <div class="card">
          <h2>已退出</h2>
          <div class="row" style="margin-top:1rem">
            <a class="btn" href="{url_for("login")}">重新登录</a>
            <a class="btn ghost" href="{url_for("index")}">首页</a>
          </div>
        </div>
        """,
        message="本地 session 已清除，并已尝试 revoke 令牌。",
    )


@app.get("/health")
def health():
    return {
        "ok": True,
        "api": API,
        "web": WEB,
        "client_id": CLIENT_ID,
        "redirect_uri": REDIRECT_URI,
        "has_client_secret": bool(CLIENT_SECRET),
    }


if __name__ == "__main__":
    # 与 DEMO_BASE 默认 127.0.0.1:5000 一致
    host = "127.0.0.1"
    port = 5000
    print(f"SproutGate Flask Demo → http://{host}:{port}")
    print(f"  API={API}  WEB={WEB}  client_id={CLIENT_ID}")
    print(f"  redirect_uri={REDIRECT_URI}")
    app.run(host=host, port=port, debug=True)
