import { marked } from "marked";

const DEFAULT_DEV_API_BASE = "http://localhost:8080";
/** 生产默认：与页面同域（nginx 反代 /api /oauth /.well-known） */
const DEFAULT_PROD_API_BASE = "https://auth.example.com";

/**
 * API 根地址（无尾斜杠）。
 * - 开发：默认 localhost:8080，可用 .env.development 覆盖
 * - 生产外网：https://auth.example.com（.env.production）
 * - 内网同源部署：可设 VITE_API_BASE= 空字符串，请求走当前页 origin + /api
 */
export const API_BASE = (() => {
  // 允许显式配置空字符串表示「同源相对」
  if (Object.prototype.hasOwnProperty.call(import.meta.env, "VITE_API_BASE")) {
    return String(import.meta.env.VITE_API_BASE ?? "")
      .trim()
      .replace(/\/+$/, "");
  }
  const fallbackBase = import.meta.env.DEV ? DEFAULT_DEV_API_BASE : DEFAULT_PROD_API_BASE;
  return fallbackBase.replace(/\/+$/, "");
})();

/** OAuth 成功回跳：当前页（不含 # fragment），与后端 `allowedReturnPrefixes` 白名单配合 */
export function getOAuthReturnTo() {
  if (typeof window === "undefined") return "";
  return `${window.location.origin}${window.location.pathname}${window.location.search}`;
}

/** `public/logo192.png`，含 Vite `base` 前缀，避免子路径部署时顶栏/开屏裂图 */
export const LOGO_192_SRC = `${import.meta.env.BASE_URL}logo192.png`;

/** 全站随机背景（`GET /api/random?format=json`，见 https://randbg.smyhub.com） */
export const RAND_BG_API_ORIGIN = "https://randbg.smyhub.com";

const SELF_SERVICE_ACCOUNT_ALPHABET = "abcdefghijklmnopqrstuvwxyz0123456789";

/** 与自助注册规则一致：随机小写字母与数字（默认长度 10） */
export function randomSelfServiceAccount(length = 10) {
  const n = Math.max(3, Math.min(32, Number(length) || 10));
  const buf = new Uint8Array(n);
  crypto.getRandomValues(buf);
  let s = "";
  for (let i = 0; i < n; i++) {
    s += SELF_SERVICE_ACCOUNT_ALPHABET[buf[i] % SELF_SERVICE_ACCOUNT_ALPHABET.length];
  }
  return s;
}

/** 输入时规范为自助注册允许的字符（小写、数字），超长截断 */
export function normalizeSelfServiceAccountInput(raw, maxLen = 32) {
  const m = Math.max(3, Math.min(32, maxLen));
  return String(raw || "")
    .toLowerCase()
    .replace(/[^a-z0-9]/g, "")
    .slice(0, m);
}

/** 浏览器侧 IP/地理（与后端写入「最后访问」字段配合使用） */
export const CLIENT_GEO_LOOKUP_URL = "https://cf-ip-geo.smyhub.com/api";

export function formatVisitDisplayLocation(payload) {
  const g = payload?.geo;
  if (!g || typeof g !== "object") return "";
  const parts = [g.countryName, g.regionName, g.cityName].filter(
    (x) => typeof x === "string" && x.trim()
  );
  return parts.join(" ");
}

export async function fetchClientVisitMeta(timeoutMs = 2800) {
  const ctrl = new AbortController();
  const id = setTimeout(() => ctrl.abort(), timeoutMs);
  try {
    const res = await fetch(CLIENT_GEO_LOOKUP_URL, {
      credentials: "omit",
      signal: ctrl.signal
    });
    clearTimeout(id);
    if (!res.ok) return { ip: "", displayLocation: "" };
    const data = await res.json();
    const ip = typeof data.ip === "string" ? data.ip.trim() : "";
    const displayLocation = formatVisitDisplayLocation(data);
    return { ip, displayLocation };
  } catch {
    clearTimeout(id);
    return { ip: "", displayLocation: "" };
  }
}

marked.setOptions({ breaks: true });
export { marked };

export const emptyForm = {
  account: "",
  password: "",
  username: "",
  email: "",
  level: 0,
  sproutCoins: 0,
  secondaryEmails: "",
  phone: "",
  avatarUrl: "",
  websiteUrl: "",
  bio: "",
  banned: false,
  banReason: ""
};

/** 后端封禁响应：`error` + 可选 `banReason`（登录/me 等 403） */
export function formatAuthBanMessage(data) {
  const base = (data && data.error && String(data.error).trim()) || "account is banned";
  const reason = data && data.banReason != null && String(data.banReason).trim();
  return reason ? `${base}：${reason}` : base;
}

/** 展示用：从完整 URL 得到「主机 + 路径」短文案 */
export function formatWebsiteLabel(url) {
  if (!url || typeof url !== "string") return "";
  try {
    const u = new URL(url);
    const path = u.pathname === "/" ? "" : u.pathname;
    return u.host + path;
  } catch {
    return url;
  }
}

/** 用户 `createdAt`（RFC3339）→ 本地可读注册时间 */
export function formatUserRegisteredAt(iso) {
  if (!iso || typeof iso !== "string") return "未知";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("zh-CN", {
    dateStyle: "long",
    timeStyle: "short"
  }).format(d);
}

/** RFC3339 / 后端存储时间 → 本地可读（用于应用接入记录等） */
export function formatIsoDateTimeReadable(iso) {
  if (!iso || typeof iso !== "string") return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("zh-CN", {
    dateStyle: "medium",
    timeStyle: "medium"
  }).format(d);
}

export const parseEmailList = (value) =>
  value.split(",").map((item) => item.trim()).filter(Boolean);

/** 可点击发信：`mailto:`，排除明显非法地址 */
export function mailtoHref(address) {
  const a = typeof address === "string" ? address.trim() : "";
  if (!a || /\s/.test(a) || a.includes("<") || a.includes(">")) return null;
  const at = a.indexOf("@");
  if (at < 1 || at === a.length - 1) return null;
  return `mailto:${a}`;
}

export function getPublicAccountFromPathname(pathname) {
  if (pathname !== "/user" && !pathname.startsWith("/user/")) return "";
  const raw = pathname === "/user" ? "" : pathname.slice("/user/".length).split("/")[0];
  if (!raw) return "";
  try {
    return decodeURIComponent(raw).trim();
  } catch {
    return raw.trim();
  }
}

/** 本站门户 OAuth 公开客户端（与后端预置 sproutgate-web 一致） */
export const PORTAL_CLIENT_ID = "sproutgate-web";
export const PORTAL_SCOPES = "openid profile email offline_access";

const PKCE_VERIFIER_KEY = "sproutgate_pkce_verifier";
const PKCE_STATE_KEY = "sproutgate_pkce_state";
const SESSION_TOKEN_KEY = "sproutgate_session_token";
const REFRESH_TOKEN_KEY = "sproutgate_refresh_token";

/** 门户 token 回调绝对地址（须注册在 OAuth 客户端 redirect_uris） */
export function getPortalRedirectUri() {
  if (typeof window === "undefined") return "";
  const base = import.meta.env.BASE_URL || "/";
  const prefix = base.endsWith("/") ? base : `${base}/`;
  try {
    return new URL("oauth/callback", `${window.location.origin}${prefix}`).href;
  } catch {
    return `${window.location.origin}/oauth/callback`;
  }
}

function base64UrlEncode(buf) {
  const bytes = buf instanceof Uint8Array ? buf : new Uint8Array(buf);
  let binary = "";
  for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i]);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

/** RFC 7636 code_verifier */
export function generateCodeVerifier(length = 64) {
  const n = Math.max(43, Math.min(128, length));
  const buf = new Uint8Array(n);
  crypto.getRandomValues(buf);
  return base64UrlEncode(buf).slice(0, n);
}

export async function challengeS256(verifier) {
  const data = new TextEncoder().encode(verifier);
  const digest = await crypto.subtle.digest("SHA-256", data);
  return base64UrlEncode(digest);
}

export function storePkceVerifier(verifier, state = "") {
  try {
    sessionStorage.setItem(PKCE_VERIFIER_KEY, verifier);
    if (state) sessionStorage.setItem(PKCE_STATE_KEY, state);
  } catch {
    /* ignore */
  }
}

export function takePkceVerifier() {
  try {
    const v = sessionStorage.getItem(PKCE_VERIFIER_KEY) || "";
    sessionStorage.removeItem(PKCE_VERIFIER_KEY);
    return v;
  } catch {
    return "";
  }
}

export function takePkceState() {
  try {
    const s = sessionStorage.getItem(PKCE_STATE_KEY) || "";
    sessionStorage.removeItem(PKCE_STATE_KEY);
    return s;
  } catch {
    return "";
  }
}

export function setSessionToken(token) {
  try {
    if (token) sessionStorage.setItem(SESSION_TOKEN_KEY, token);
    else sessionStorage.removeItem(SESSION_TOKEN_KEY);
  } catch {
    /* ignore */
  }
}

export function getSessionToken() {
  try {
    return sessionStorage.getItem(SESSION_TOKEN_KEY) || "";
  } catch {
    return "";
  }
}

export function setRefreshToken(token) {
  try {
    if (token) localStorage.setItem(REFRESH_TOKEN_KEY, token);
    else localStorage.removeItem(REFRESH_TOKEN_KEY);
  } catch {
    /* ignore */
  }
}

export function getRefreshToken() {
  try {
    return localStorage.getItem(REFRESH_TOKEN_KEY) || "";
  } catch {
    return "";
  }
}

export function clearOAuthTokens() {
  try {
    localStorage.removeItem("sproutgate_token");
    localStorage.removeItem("sproutgate_token_expires_at");
    localStorage.removeItem(REFRESH_TOKEN_KEY);
    sessionStorage.removeItem(SESSION_TOKEN_KEY);
    sessionStorage.removeItem(PKCE_VERIFIER_KEY);
    sessionStorage.removeItem(PKCE_STATE_KEY);
  } catch {
    /* ignore */
  }
}

/** 用 access + 可选 refresh 写入本地会话 */
export function persistTokenResponse(data) {
  if (!data?.access_token) return;
  localStorage.setItem("sproutgate_token", data.access_token);
  if (data.expires_in) {
    const exp = new Date(Date.now() + Number(data.expires_in) * 1000).toISOString();
    localStorage.setItem("sproutgate_token_expires_at", exp);
  } else if (data.expiresAt) {
    localStorage.setItem("sproutgate_token_expires_at", data.expiresAt);
  }
  if (data.refresh_token) setRefreshToken(data.refresh_token);
}

/**
 * 本站门户：session → authorization code → access_token（PKCE）。
 * 成功返回 token 响应 JSON。
 */
export async function exchangePortalTokens(sessionToken) {
  const verifier = generateCodeVerifier();
  const challenge = await challengeS256(verifier);
  const state = generateCodeVerifier(32);
  storePkceVerifier(verifier, state);
  const redirectUri = getPortalRedirectUri();
  const authRes = await fetch(`${API_BASE}/oauth/authorize`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${sessionToken}`
    },
    body: JSON.stringify({
      client_id: PORTAL_CLIENT_ID,
      redirect_uri: redirectUri,
      response_type: "code",
      scope: PORTAL_SCOPES,
      state,
      code_challenge: challenge,
      code_challenge_method: "S256",
      decision: "allow",
      session_token: sessionToken
    })
  });
  const authData = await authRes.json().catch(() => ({}));
  if (!authRes.ok) {
    const err = new Error(authData.error_description || authData.error || "授权失败");
    err.status = authRes.status;
    err.data = authData;
    throw err;
  }
  const redirectTo = authData.redirect_to || "";
  const codeUrl = new URL(redirectTo, window.location.origin);
  const code = codeUrl.searchParams.get("code");
  const retState = codeUrl.searchParams.get("state");
  if (!code) {
    const errDesc = codeUrl.searchParams.get("error_description") || codeUrl.searchParams.get("error");
    throw new Error(errDesc || "未获得授权码");
  }
  if (retState && retState !== state) {
    throw new Error("state 校验失败");
  }
  const body = new URLSearchParams();
  body.set("grant_type", "authorization_code");
  body.set("code", code);
  body.set("redirect_uri", redirectUri);
  body.set("client_id", PORTAL_CLIENT_ID);
  body.set("code_verifier", takePkceVerifier() || verifier);
  const tokenRes = await fetch(`${API_BASE}/oauth/token`, {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: body.toString()
  });
  const tokenData = await tokenRes.json().catch(() => ({}));
  if (!tokenRes.ok) {
    throw new Error(tokenData.error_description || tokenData.error || "换取令牌失败");
  }
  persistTokenResponse(tokenData);
  return tokenData;
}

/** 第三方授权：session + 同意 → redirect_to（带 code） */
export async function completeThirdPartyAuthorize(sessionToken, authFlow, decision = "allow") {
  const res = await fetch(`${API_BASE}/oauth/authorize`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${sessionToken}`
    },
    body: JSON.stringify({
      client_id: authFlow.clientId,
      redirect_uri: authFlow.redirectUri,
      response_type: authFlow.responseType || "code",
      scope: authFlow.scopeRaw || authFlow.scopes?.join(" ") || PORTAL_SCOPES,
      state: authFlow.state || "",
      nonce: authFlow.nonce || "",
      code_challenge: authFlow.codeChallenge || "",
      code_challenge_method: authFlow.codeChallengeMethod || "",
      decision,
      session_token: sessionToken
    })
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error_description || data.error || "授权失败");
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data.redirect_to || "";
}

export async function refreshAccessToken() {
  const refresh = getRefreshToken();
  if (!refresh) return null;
  const body = new URLSearchParams();
  body.set("grant_type", "refresh_token");
  body.set("refresh_token", refresh);
  body.set("client_id", PORTAL_CLIENT_ID);
  const res = await fetch(`${API_BASE}/oauth/token`, {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: body.toString()
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    setRefreshToken("");
    return null;
  }
  persistTokenResponse(data);
  return data;
}

export function getAuthFlowFromSearch(search) {
  const params = new URLSearchParams(search);
  const redirectUri = (params.get("redirect_uri") || params.get("return_url") || "").trim();
  const scopeRaw = (params.get("scope") || "").trim();
  const scopes = scopeRaw
    ? scopeRaw.split(/[\s+]+/).map((s) => s.trim()).filter(Boolean)
    : [];
  return {
    redirectUri,
    state: (params.get("state") || "").trim(),
    prompt: (params.get("prompt") || "").trim(),
    clientId: (params.get("client_id") || "").trim(),
    clientName: (params.get("client_name") || "").trim(),
    scopes,
    scopeRaw,
    responseType: (params.get("response_type") || "code").trim(),
    nonce: (params.get("nonce") || "").trim(),
    codeChallenge: (params.get("code_challenge") || "").trim(),
    codeChallengeMethod: (params.get("code_challenge_method") || "").trim()
  };
}

/** 授权页展示用：回跳地址可读标签（主机 + 路径） */
export function formatOAuthRedirectLabel(redirectUri) {
  if (!redirectUri || typeof redirectUri !== "string") return "—";
  const t = redirectUri.trim();
  if (!t) return "—";
  try {
    const u = new URL(t, typeof window !== "undefined" ? window.location.href : "https://example.com");
    const path = u.pathname === "/" ? "" : u.pathname;
    return `${u.host}${path}` || u.host;
  } catch {
    return t.length > 64 ? `${t.slice(0, 61)}…` : t;
  }
}

const AUTH_CLIENT_ID_KEY = "sproutgate_auth_client_id";
const AUTH_CLIENT_NAME_KEY = "sproutgate_auth_client_name";

/** 从统一登录 URL 上的 `client_id` / `client_name` 写入 session，后续请求带 `X-Auth-Client` 头以便记录接入应用 */
export function persistAuthClientFromFlow(authFlow) {
  if (!authFlow?.clientId) return;
  try {
    sessionStorage.setItem(AUTH_CLIENT_ID_KEY, authFlow.clientId);
    if (authFlow.clientName) sessionStorage.setItem(AUTH_CLIENT_NAME_KEY, authFlow.clientName);
  } catch {
    /* ignore */
  }
}

export function authClientFetchHeaders() {
  try {
    const id = (sessionStorage.getItem(AUTH_CLIENT_ID_KEY) || "").trim();
    const name = (sessionStorage.getItem(AUTH_CLIENT_NAME_KEY) || "").trim();
    const h = {};
    if (id) h["X-Auth-Client"] = id;
    if (name) h["X-Auth-Client-Name"] = name;
    return h;
  } catch {
    return {};
  }
}

export function clearAuthClientContext() {
  try {
    sessionStorage.removeItem(AUTH_CLIENT_ID_KEY);
    sessionStorage.removeItem(AUTH_CLIENT_NAME_KEY);
  } catch {
    /* ignore */
  }
}

/** @deprecated 旧版 hash JWT 回跳；Authorization Code 请用 query code */
export function buildAuthCallbackUrl(redirectUri, payload) {
  const url = new URL(redirectUri, window.location.href);
  const hashParams = new URLSearchParams(url.hash ? url.hash.slice(1) : "");
  Object.entries(payload).forEach(([key, value]) => {
    if (value === undefined || value === null || value === "") return;
    hashParams.set(key, String(value));
  });
  url.hash = hashParams.toString();
  return url.toString();
}

/** 用户拒绝授权：OAuth2 标准 query error */
export function buildAuthDenyCallbackUrl(redirectUri, state = "") {
  if (!redirectUri || typeof redirectUri !== "string") return "";
  const url = new URL(redirectUri, window.location.href);
  const q = url.searchParams;
  q.set("error", "access_denied");
  q.set("error_description", "resource_owner_denied");
  if (state) q.set("state", String(state));
  url.search = q.toString();
  url.hash = "";
  return url.toString();
}
