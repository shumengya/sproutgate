import React, { useEffect, useRef, useState } from "react";
import {
  API_BASE,
  formatAuthBanMessage,
  persistTokenResponse
} from "../config";

/**
 * 扫码落地页：系统相机扫码打开后确认登录。
 * 路由：/qr-claim?ticket=...
 * claim 成功后直接写入 access_token，不再走 OAuth code 交换。
 */
export default function QRClaimPage({ onReady }) {
  const ticket = new URLSearchParams(window.location.search).get("ticket") || "";
  const [preview, setPreview] = useState(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [claiming, setClaiming] = useState(false);
  const claimLock = useRef(false);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      if (!ticket.trim()) {
        setError("缺少二维码参数，请重新扫描");
        setLoading(false);
        onReady?.();
        return;
      }
      try {
        const res = await fetch(
          `${API_BASE}/api/auth/qr-login/preview?ticket=${encodeURIComponent(ticket.trim())}`
        );
        const data = await res.json().catch(() => ({}));
        if (cancelled) return;
        if (!res.ok) {
          setError(data.error || "无法识别二维码");
        } else if (!data.usable) {
          const map = {
            consumed: "二维码状态异常，请让对方重新生成",
            expired: "二维码已过期，请让对方重新生成",
            revoked: "二维码已作废",
            not_found: "二维码无效",
            invalid: "无法登录该账户"
          };
          setError(map[data.status] || "二维码不可用");
        } else {
          setPreview(data);
        }
      } catch {
        if (!cancelled) setError("网络错误，请稍后重试");
      } finally {
        if (!cancelled) {
          setLoading(false);
          onReady?.();
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [ticket, onReady]);

  const handleClaim = async () => {
    if (claimLock.current || claiming) return;
    claimLock.current = true;
    setClaiming(true);
    setError("");
    try {
      const res = await fetch(`${API_BASE}/api/auth/qr-login/claim`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ticket: ticket.trim() })
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        throw new Error(
          res.status === 403 ? formatAuthBanMessage(data) : (data.error || "登录失败")
        );
      }
      // 优先使用 access_token（后端已直接签发）
      if (data.access_token) {
        persistTokenResponse(data);
      } else if (data.sessionToken || data.session_token) {
        // 兼容旧响应：仅 session 时无法可靠换 access，提示刷新对方二维码
        throw new Error("服务端未返回 access_token，请更新后端后重试");
      } else {
        throw new Error("未返回登录令牌");
      }
      const base = import.meta.env.BASE_URL || "/";
      window.location.replace(new URL(base, window.location.origin).href);
    } catch (e) {
      setError(e.message || "登录失败");
      setClaiming(false);
      claimLock.current = false;
    }
  };

  const homeHref = import.meta.env.BASE_URL || "/";

  return (
    <div className="panel qr-claim-panel">
      <div className="card form auth-card qr-claim-card">
        <div className="auth-form-head">
          <h2>扫码登录</h2>
          <p className="auth-form-lead">确认后将在本设备登录对应账户</p>
        </div>
        <div className="auth-form-body">
          {loading && <p className="muted">正在识别二维码…</p>}
          {!loading && preview && !error && (
            <div className="qr-claim-preview">
              {preview.avatarUrl ? (
                <img className="qr-claim-avatar" src={preview.avatarUrl} alt="" />
              ) : (
                <div className="qr-claim-avatar qr-claim-avatar--ph" aria-hidden>
                  {(preview.username || preview.account || "?").slice(0, 1)}
                </div>
              )}
              <div className="qr-claim-who">
                <div className="qr-claim-name">{preview.username || preview.account}</div>
                <div className="qr-claim-account mono">@{preview.account}</div>
              </div>
              {preview.expiresAt ? (
                <p className="hint">有效期至 {new Date(preview.expiresAt).toLocaleString()}</p>
              ) : null}
            </div>
          )}
          {error && (
            <div className="error auth-form-alert" role="alert">
              {error}
            </div>
          )}
        </div>
        <div className="auth-form-actions">
          {preview && !error ? (
            <button
              type="button"
              className="primary auth-submit"
              disabled={claiming}
              onClick={handleClaim}
            >
              {claiming ? "登录中…" : "确认登录"}
            </button>
          ) : null}
          <a className="auth-footer-back" href={homeHref} style={{ textAlign: "center", display: "block" }}>
            返回首页
          </a>
        </div>
      </div>
    </div>
  );
}
