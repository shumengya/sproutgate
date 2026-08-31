import React, { useEffect, useState } from "react";
import {
  API_BASE,
  PORTAL_CLIENT_ID,
  getPortalRedirectUri,
  persistTokenResponse,
  takePkceState,
  takePkceVerifier
} from "../config";

/**
 * 本站门户 OAuth 回调：?code=&state= → POST /oauth/token → 跳转用户中心。
 * 正常登录流会在页内直接换 token；此页用于兼容浏览器整页跳转 authorize。
 */
export default function OAuthCallback({ onReady }) {
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const params = new URLSearchParams(window.location.search);
        const err = params.get("error");
        if (err) {
          throw new Error(params.get("error_description") || err);
        }
        const code = params.get("code");
        if (!code) throw new Error("缺少 authorization code");
        const state = params.get("state") || "";
        const expected = takePkceState();
        if (expected && state && expected !== state) {
          throw new Error("state 校验失败");
        }
        const verifier = takePkceVerifier();
        if (!verifier) throw new Error("缺少 PKCE verifier，请重新登录");
        const body = new URLSearchParams();
        body.set("grant_type", "authorization_code");
        body.set("code", code);
        body.set("redirect_uri", getPortalRedirectUri());
        body.set("client_id", PORTAL_CLIENT_ID);
        body.set("code_verifier", verifier);
        const res = await fetch(`${API_BASE}/oauth/token`, {
          method: "POST",
          headers: { "Content-Type": "application/x-www-form-urlencoded" },
          body: body.toString()
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          throw new Error(data.error_description || data.error || "换取令牌失败");
        }
        persistTokenResponse(data);
        if (cancelled) return;
        const base = import.meta.env.BASE_URL || "/";
        window.location.replace(new URL(base, window.location.origin).href);
      } catch (e) {
        if (!cancelled) setError(e.message || "回调处理失败");
      } finally {
        if (!cancelled && onReady) onReady();
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [onReady]);

  return (
    <div className="panel" style={{ padding: "2rem", textAlign: "center" }}>
      {error ? (
        <>
          <p className="error">{error}</p>
          <p>
            <a href={import.meta.env.BASE_URL || "/"}>返回用户中心</a>
          </p>
        </>
      ) : (
        <p className="muted">正在完成登录…</p>
      )}
    </div>
  );
}
