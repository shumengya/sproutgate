import React from "react";
import icons from "../../icons";
import { IconLabel } from "../common";
import OAuthPillButtons from "../oauth/OAuthPillButtons";
import TurnstileWidget from "../oauth/TurnstileWidget";
import QRWebScanner from "../oauth/QRWebScanner";

export default function UserPortalAuthSection({
  isAuthFlow,
  oauthStandalone = false,
  user,
  mode,
  setMode,
  account,
  setAccount,
  password,
  setPassword,
  loading,
  error,
  setError,
  handleLogin,
  registerForm,
  handleRegisterChange,
  registerSent,
  registerExpiresAt,
  registerLoading,
  registerError,
  registerMessage,
  handleSendCode,
  handleVerifyRegister,
  setRegisterError,
  setRegisterMessage,
  registrationRequireInvite,
  inviteRegisterReward = 10,
  registrationAccountMin = 3,
  registrationAccountMax = 32,
  resetRegisterFlow,
  resetForm,
  handleResetChange,
  resetSent,
  resetExpiresAt,
  resetLoading,
  resetError,
  resetMessage,
  handleSendReset,
  handleResetPassword,
  setResetError,
  setResetMessage,
  githubOAuthEnabled = false,
  giteaOAuthEnabled = false,
  googleOAuthEnabled = false,
  microsoftOAuthEnabled = false,
  linuxdoOAuthEnabled = false,
  oauthLogos = {},
  onOAuthLogin,
  turnstileEnabled = false,
  turnstileSiteKey = "",
  onLoginTurnstileToken,
  loginTurnstileRef,
  onRegisterTurnstileToken,
  registerTurnstileRef,
  onQRScanLogin,
  qrScanLoading = false,
  qrScanError = ""
}) {
  return (
    <>
      {!user && mode === "login" && (
        <form className="card form auth-card" onSubmit={handleLogin}>
          <div className="auth-form-head">
            <h2>登录</h2>
            <p className="auth-form-lead">使用萌芽统一账户进入用户中心</p>
            {isAuthFlow && oauthStandalone && (
              <div className="hint auth-form-hint">登录成功后，需在下一页确认向第三方应用授予的权限，再返回应用。</div>
            )}
            {isAuthFlow && !oauthStandalone && (
              <div className="hint auth-form-hint">你正在通过统一登录为外部应用授权。</div>
            )}
          </div>
          <div className="auth-login-tabs" role="tablist">
            <button type="button" role="tab" className="auth-login-tab is-active" aria-selected="true">
              密码登录
            </button>
            <button
              type="button"
              role="tab"
              className="auth-login-tab"
              aria-selected="false"
              onClick={() => {
                setMode("qr");
                setError("");
              }}
            >
              扫码登录
            </button>
          </div>
          <div className="auth-form-body">
            <label className="auth-field">
              <IconLabel icon={icons.account} text="账户" />
              <input
                value={account}
                onChange={(e) => setAccount(e.target.value)}
                placeholder="请输入账户"
                autoComplete="username"
                name="account"
              />
            </label>
            <label className="auth-field">
              <IconLabel icon={icons.password} text="密码" />
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="请输入密码"
                autoComplete="current-password"
                name="password"
              />
            </label>
            {error && (
              <div className="error auth-form-alert" role="alert">
                {error}
              </div>
            )}
          </div>
          {turnstileEnabled && turnstileSiteKey && (
            <div className="auth-turnstile-wrap">
              <TurnstileWidget
                ref={loginTurnstileRef}
                siteKey={turnstileSiteKey}
                onToken={onLoginTurnstileToken}
              />
            </div>
          )}
          <div className="auth-form-actions">
            <button type="submit" className="primary auth-submit" disabled={loading}>
              {loading ? "登录中…" : "登录"}
            </button>
          </div>
          <OAuthPillButtons
            githubOAuthEnabled={githubOAuthEnabled}
            giteaOAuthEnabled={giteaOAuthEnabled}
            googleOAuthEnabled={googleOAuthEnabled}
            microsoftOAuthEnabled={microsoftOAuthEnabled}
            linuxdoOAuthEnabled={linuxdoOAuthEnabled}
            oauthLogos={oauthLogos}
            onOAuthLogin={onOAuthLogin}
            disabled={loading}
          />
          <div className="auth-form-footer">
            <button
              type="button"
              className="auth-footer-link"
              onClick={() => {
                setMode("register");
                setError("");
                resetRegisterFlow?.();
                setRegisterError("");
                setRegisterMessage("");
              }}
            >
              注册账号
            </button>
            <span className="auth-footer-sep" aria-hidden />
            <button
              type="button"
              className="auth-footer-link"
              onClick={() => {
                setMode("reset");
                setError("");
              }}
            >
              忘记密码
            </button>
          </div>
        </form>
      )}

      {!user && mode === "qr" && (
        <div className="card form auth-card">
          <div className="auth-form-head">
            <h2>扫码登录</h2>
            <p className="auth-form-lead">使用网页摄像头扫描已登录设备上的二维码</p>
          </div>
          <div className="auth-login-tabs" role="tablist">
            <button
              type="button"
              role="tab"
              className="auth-login-tab"
              onClick={() => {
                setMode("login");
                setError("");
              }}
            >
              密码登录
            </button>
            <button type="button" role="tab" className="auth-login-tab is-active" aria-selected="true">
              扫码登录
            </button>
          </div>
          <div className="auth-form-body">
            <QRWebScanner active={!qrScanLoading} onScan={(ticket) => onQRScanLogin?.(ticket)} />
            {qrScanLoading ? (
              <p className="hint" style={{ textAlign: "center", marginTop: 10 }}>
                正在登录…
              </p>
            ) : null}
            <p className="hint qr-login-guide-mini">
              请在另一台<strong>已登录</strong>设备的用户中心打开「显示登录二维码」，对准下方取景框。
              同一码在有效期内可给多台设备扫。浏览器需允许摄像头（HTTPS 或 localhost）。
            </p>
            {(qrScanError || error) && (
              <div className="error auth-form-alert" role="alert">
                {qrScanError || error}
              </div>
            )}
          </div>
          <div className="auth-form-footer">
            <button
              type="button"
              className="auth-footer-link"
              onClick={() => {
                setMode("register");
                setError("");
                resetRegisterFlow?.();
                setRegisterError("");
                setRegisterMessage("");
              }}
            >
              注册账号
            </button>
            <span className="auth-footer-sep" aria-hidden />
            <button
              type="button"
              className="auth-footer-link"
              onClick={() => {
                setMode("reset");
                setError("");
              }}
            >
              忘记密码
            </button>
          </div>
        </div>
      )}

      {!user && mode === "register" && (
        <form className="card form auth-card" onSubmit={registerSent ? handleVerifyRegister : handleSendCode}>
          <div className="auth-form-head">
            <h2>注册账号</h2>
            <p className="auth-form-lead">创建萌芽统一账户，验证码将发送至你的邮箱</p>
          </div>
          {!registerSent && turnstileEnabled && turnstileSiteKey && (
            <div className="auth-turnstile-wrap auth-turnstile-wrap--register-oauth">
              <TurnstileWidget
                ref={registerTurnstileRef}
                siteKey={turnstileSiteKey}
                onToken={onRegisterTurnstileToken}
              />
            </div>
          )}
          {!registerSent && (
            <OAuthPillButtons
              variant="underLead"
              githubOAuthEnabled={githubOAuthEnabled}
              giteaOAuthEnabled={giteaOAuthEnabled}
              googleOAuthEnabled={googleOAuthEnabled}
              microsoftOAuthEnabled={microsoftOAuthEnabled}
              linuxdoOAuthEnabled={linuxdoOAuthEnabled}
              oauthLogos={oauthLogos}
              onOAuthLogin={onOAuthLogin}
              disabled={registerLoading}
            />
          )}
          <div className="auth-form-body">
            <label className="auth-field">
              <IconLabel
                icon={icons.account}
                text="账户"
                hint={`（${registrationAccountMin}–${registrationAccountMax} 位小写字母与数字）`}
              />
              <input
                value={registerForm.account}
                onChange={(e) => handleRegisterChange("account", e.target.value)}
                placeholder="已随机生成，可改写"
                autoComplete="off"
              />
            </label>
            <label className="auth-field">
              <IconLabel icon={icons.password} text="密码" />
              <input type="password" value={registerForm.password} onChange={(e) => handleRegisterChange("password", e.target.value)} placeholder="请输入密码" />
            </label>
            <label className="auth-field">
              <IconLabel icon={icons.username} text="用户名" />
              <input value={registerForm.username} onChange={(e) => handleRegisterChange("username", e.target.value)} placeholder="可选" />
            </label>
            <label className="auth-field">
              <IconLabel icon={icons.email} text="邮箱" />
              <input value={registerForm.email} onChange={(e) => handleRegisterChange("email", e.target.value)} placeholder="用于接收验证码" />
            </label>
            {(registrationRequireInvite || !registerSent) && (
              <label className="auth-field">
                <IconLabel
                  icon={icons.token}
                  text="邀请码"
                  hint={registrationRequireInvite ? "（必填）" : "（选填）"}
                />
                <input
                  value={registerForm.inviteCode || ""}
                  onChange={(e) => handleRegisterChange("inviteCode", e.target.value)}
                  placeholder={registrationRequireInvite ? "请输入管理员发放的邀请码" : "有邀请码可填写，无则留空"}
                  disabled={registerSent}
                  autoCapitalize="characters"
                />
              </label>
            )}
            {!registerSent && inviteRegisterReward > 0 && (
              <div className="hint">使用有效邀请码完成注册后，将获得 {inviteRegisterReward} 萌芽币。</div>
            )}
            {registerSent && (
              <label className="auth-field">
                <IconLabel icon={icons.token} text="邮箱验证码" />
                <input value={registerForm.code} onChange={(e) => handleRegisterChange("code", e.target.value)} placeholder="6 位验证码" />
              </label>
            )}
            {registerExpiresAt && <div className="hint">验证码有效期至：{registerExpiresAt}</div>}
            {registerError && <div className="error auth-form-alert" role="alert">{registerError}</div>}
            {registerMessage && <div className="success auth-form-alert">{registerMessage}</div>}
          </div>
          <div className="auth-form-actions">
            <button type="submit" className="primary auth-submit" disabled={registerLoading}>
              {registerLoading ? "处理中…" : registerSent ? "完成注册" : "发送验证码"}
            </button>
            <button
              type="button"
              className="auth-footer-back"
              onClick={() => { setMode("login"); resetRegisterFlow?.(); setRegisterError(""); setRegisterMessage(""); }}
            >
              返回登录
            </button>
          </div>
        </form>
      )}

      {!user && mode === "reset" && (
        <form className="card form auth-card" onSubmit={resetSent ? handleResetPassword : handleSendReset}>
          <div className="auth-form-head">
            <h2>重置密码</h2>
            <p className="auth-form-lead">输入注册邮箱接收验证码，即可设置新密码</p>
          </div>
          <div className="auth-form-body">
            <label className="auth-field">
              <IconLabel icon={icons.email} text="注册邮箱" />
              <input
                type="email"
                autoComplete="email"
                value={resetForm.email}
                onChange={(e) => handleResetChange("email", e.target.value)}
                placeholder="请输入注册时使用的邮箱"
                disabled={resetSent}
              />
            </label>
            {resetSent && (
              <>
                <label className="auth-field">
                  <IconLabel icon={icons.token} text="邮箱验证码" />
                  <input value={resetForm.code} onChange={(e) => handleResetChange("code", e.target.value)} placeholder="6 位验证码" autoComplete="one-time-code" />
                </label>
                <label className="auth-field">
                  <IconLabel icon={icons.password} text="新密码" />
                  <input type="password" value={resetForm.newPassword} onChange={(e) => handleResetChange("newPassword", e.target.value)} placeholder="输入新密码" autoComplete="new-password" />
                </label>
              </>
            )}
            {resetExpiresAt && <div className="hint">验证码有效期至：{resetExpiresAt}</div>}
            {resetError && <div className="error auth-form-alert" role="alert">{resetError}</div>}
            {resetMessage && <div className="success auth-form-alert">{resetMessage}</div>}
          </div>
          <div className="auth-form-actions">
            <button type="submit" className="primary auth-submit" disabled={resetLoading}>
              {resetLoading ? "处理中…" : resetSent ? "确认重置" : "发送重置邮件"}
            </button>
            <button
              type="button"
              className="auth-footer-back"
              onClick={() => { setMode("login"); setResetError(""); setResetMessage(""); }}
            >
              返回登录
            </button>
          </div>
        </form>
      )}
    </>
  );
}
