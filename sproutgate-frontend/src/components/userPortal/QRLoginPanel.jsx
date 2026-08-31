import React, { useCallback, useEffect, useRef, useState } from "react";
import { API_BASE } from "../../config";

/**
 * 已登录用户：生成「登录二维码」，供其他设备扫描快速登录。
 */
export default function QRLoginPanel() {
  const [open, setOpen] = useState(false);
  const [ticket, setTicket] = useState("");
  const [qrUrl, setQrUrl] = useState("");
  const [expiresAt, setExpiresAt] = useState("");
  const [status, setStatus] = useState(""); // pending | expired | revoked
  const [lastClaimHint, setLastClaimHint] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const pollRef = useRef(null);

  const stopPoll = () => {
    if (pollRef.current) {
      clearInterval(pollRef.current);
      pollRef.current = null;
    }
  };

  const revoke = useCallback(async (t) => {
    if (!t) return;
    const token = localStorage.getItem("sproutgate_token") || "";
    try {
      await fetch(`${API_BASE}/api/auth/qr-login/revoke`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${token}`
        },
        body: JSON.stringify({ ticket: t })
      });
    } catch {
      /* ignore */
    }
  }, []);

  const close = useCallback(async () => {
    stopPoll();
    if (ticket && status === "pending") {
      await revoke(ticket);
    }
    setOpen(false);
    setTicket("");
    setQrUrl("");
    setExpiresAt("");
    setStatus("");
    setLastClaimHint("");
    setError("");
  }, [ticket, status, revoke]);

  const createTicket = async () => {
    setLoading(true);
    setError("");
    setStatus("");
    stopPoll();
    try {
      const token = localStorage.getItem("sproutgate_token") || "";
      if (!token) throw new Error("请先登录");
      const res = await fetch(`${API_BASE}/api/auth/qr-login/create`, {
        method: "POST",
        headers: { Authorization: `Bearer ${token}` }
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || "生成失败");
      setTicket(data.ticket || "");
      setQrUrl(data.qrImageUrl || `${API_BASE}/api/auth/qr-login/qr.png?ticket=${encodeURIComponent(data.ticket)}`);
      setExpiresAt(data.expiresAt || "");
      setStatus("pending");
      setLastClaimHint("");
      setOpen(true);

      const t = data.ticket;
      pollRef.current = setInterval(async () => {
        try {
          const r = await fetch(
            `${API_BASE}/api/auth/qr-login/status?ticket=${encodeURIComponent(t)}`,
            { headers: { Authorization: `Bearer ${token}` } }
          );
          const d = await r.json().catch(() => ({}));
          if (!r.ok) return;
          // 有效期内可多设备复用；仅过期/作废时结束
          if (d.status === "expired" || d.status === "revoked") {
            setStatus(d.status);
            stopPoll();
          } else if (d.status === "pending" || d.status === "consumed") {
            setStatus("pending");
          }
        } catch {
          /* ignore poll errors */
        }
      }, 2000);
    } catch (e) {
      setError(e.message || "生成失败");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => () => stopPoll(), []);

  const refresh = () => {
    createTicket();
  };

  return (
    <div className="profile-section qr-login-section">
      <div className="profile-section-title">扫码登录</div>
      <p className="hint qr-login-hint">
        在本机生成二维码，其他设备用登录页「扫码登录」或系统相机扫码，即可快速登录当前账户。
        同一二维码在有效期内可被多台设备重复扫码；过期或点「关闭」后作废。
      </p>
      <div className="actions">
        <button type="button" className="primary" onClick={createTicket} disabled={loading}>
          {loading ? "生成中…" : open ? "刷新二维码" : "显示登录二维码"}
        </button>
        {open ? (
          <button type="button" className="ghost" onClick={close}>
            关闭
          </button>
        ) : null}
      </div>
      {error ? <div className="error" style={{ marginTop: 10 }}>{error}</div> : null}

      {open && (
        <div className="qr-login-modal-card">
          {status === "pending" && qrUrl ? (
            <>
              <img className="qr-login-img" src={qrUrl} alt="登录二维码" width={220} height={220} />
              <p className="qr-login-status">有效期内可多台设备扫码登录</p>
              {expiresAt ? (
                <p className="hint">有效期至 {new Date(expiresAt).toLocaleTimeString()}</p>
              ) : null}
              {lastClaimHint ? <p className="hint">{lastClaimHint}</p> : null}
            </>
          ) : null}
          {status === "expired" || status === "revoked" ? (
            <div className="qr-login-expired">
              <p className="error">二维码已失效</p>
              <button type="button" className="primary" onClick={refresh}>
                重新生成
              </button>
            </div>
          ) : null}
        </div>
      )}
    </div>
  );
}
