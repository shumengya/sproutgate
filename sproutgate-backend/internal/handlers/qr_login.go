package handlers

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"

	"sproutgate-backend/internal/auth"
	"sproutgate-backend/internal/storage"
)

// publicWebBaseForQR 扫码落地页（统一登录前端）。
func publicWebBaseForQR() string {
	if b := strings.TrimSpace(os.Getenv("PUBLIC_WEB_BASE")); b != "" {
		return strings.TrimRight(b, "/")
	}
	return "http://localhost:5173"
}

// QRLoginCreate POST /api/auth/qr-login/create
// 已登录用户生成短时登录二维码（供其他设备扫描快速登录）。
func (h *Handler) QRLoginCreate(c *gin.Context) {
	tok := bearerToken(c.GetHeader("Authorization"))
	if tok == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
		return
	}
	claims, err := h.parseAccessClaims(tok)
	if err != nil {
		// 也允许 session token（刚登录尚未换 access 的情况）
		claims, err = h.parseSessionClaims(tok)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
	}
	user, found, err := h.store.GetUser(claims.Account)
	if err != nil || !found {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if user.Banned {
		writeBanJSON(c, user.BanReason)
		return
	}
	if claims.TokenEpoch != user.TokenEpoch {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "token revoked"})
		return
	}
	ticket, err := h.store.CreateQRLoginTicket(user.Account, storage.DefaultQRLoginTTL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create ticket"})
		return
	}
	web := publicWebBaseForQR()
	claimURL := web + "/qr-claim?ticket=" + ticket.Ticket
	apiBase := publicIssuerBase(c)
	qrImageURL := ""
	if apiBase != "" {
		qrImageURL = apiBase + "/api/auth/qr-login/qr.png?ticket=" + ticket.Ticket
	}
	c.JSON(http.StatusOK, gin.H{
		"ticket":     ticket.Ticket,
		"expiresAt":  ticket.ExpiresAt.Format(time.RFC3339),
		"expiresIn":  int(storage.DefaultQRLoginTTL.Seconds()),
		"claimUrl":   claimURL,
		"qrImageUrl": qrImageURL,
		"account":    user.Account,
		"username":   user.Username,
	})
}

// QRLoginStatus GET /api/auth/qr-login/status?ticket=
// 生成端轮询：是否已被其他设备使用。
func (h *Handler) QRLoginStatus(c *gin.Context) {
	ticketID := strings.TrimSpace(c.Query("ticket"))
	if ticketID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ticket is required"})
		return
	}
	t, found, err := h.store.GetQRLoginTicket(ticketID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load ticket"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "ticket not found", "status": "not_found"})
		return
	}
	// 可选：仅创建者可查（Bearer 与 ticket.account 一致）
	if authz := bearerToken(c.GetHeader("Authorization")); authz != "" {
		if claims, err := h.parseAnyClaims(authz); err == nil && claims.Account != t.Account {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
	}
	st := t.EffectiveStatus()
	c.JSON(http.StatusOK, gin.H{
		"ticket":    t.Ticket,
		"status":    st,
		"expiresAt": t.ExpiresAt.Format(time.RFC3339),
		"account":   t.Account,
	})
}

// QRLoginClaim POST /api/auth/qr-login/claim
// 未登录设备扫码后兑换 session（一次性）。
func (h *Handler) QRLoginClaim(c *gin.Context) {
	var req struct {
		Ticket string `json:"ticket"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	req.Ticket = strings.TrimSpace(req.Ticket)
	if req.Ticket == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ticket is required"})
		return
	}
	// 预检（便于友好错误）
	t, found, err := h.store.GetQRLoginTicket(req.Ticket)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load ticket"})
		return
	}
	if !found {
		c.JSON(http.StatusBadRequest, gin.H{"error": "二维码无效或已过期"})
		return
	}
	st := t.EffectiveStatus()
	if st == "expired" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "二维码已过期，请让对方重新生成"})
		return
	}
	if st == storage.QRLoginStatusRevoked {
		c.JSON(http.StatusBadRequest, gin.H{"error": "二维码已作废"})
		return
	}

	// 有效期内可多台设备重复扫码登录（不再一次性作废）
	account, err := h.store.ClaimQRLoginTicket(req.Ticket)
	if err != nil {
		msg := err.Error()
		switch msg {
		case "ticket expired":
			msg = "二维码已过期，请让对方重新生成"
		case "ticket revoked":
			msg = "二维码已作废"
		case "ticket not found":
			msg = "二维码无效"
		case "ticket not bound":
			msg = "二维码无效"
		default:
			msg = "扫码登录失败"
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}
	user, found, err := h.store.GetUser(account)
	if err != nil || !found {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户不存在"})
		return
	}
	if user.Banned {
		writeBanJSON(c, user.BanReason)
		return
	}

	// 直接签发门户 access_token（避免前端再走 OAuth code 交换失败导致「票已用但未登录」）
	scopeStr := storage.DefaultOIDCScopes
	access, accessExp, err := h.store.TokenSigner().Generate(auth.TokenInput{
		Account:    user.Account,
		TokenEpoch: user.TokenEpoch,
		TokenUse:   auth.TokenUseAccess,
		ClientID:   storage.PortalClientID,
		Scope:      scopeStr,
		Audience:   []string{storage.PortalClientID},
		TTL:        storage.DefaultAccessTokenTTL,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create access token"})
		return
	}
	session, sessionExp, err := h.store.TokenSigner().Generate(auth.TokenInput{
		Account:    user.Account,
		TokenEpoch: user.TokenEpoch,
		TokenUse:   auth.TokenUseSession,
		TTL:        storage.DefaultSessionTokenTTL,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create session"})
		return
	}

	resp := gin.H{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   int(storage.DefaultAccessTokenTTL.Seconds()),
		"expiresAt":    accessExp.Format(time.RFC3339),
		"scope":        scopeStr,
		"sessionToken": session,
		"sessionExpiresAt": sessionExp.Format(time.RFC3339),
		"user":         user.OwnerPublic(),
	}
	// 带 offline_access 时发 refresh，便于扫码端续期
	if raw, rerr := auth.RandomURLToken(48); rerr == nil {
		_ = h.store.SaveRefreshToken(raw, storage.PortalClientID, user.Account, storage.ParseScopeString(scopeStr), user.TokenEpoch, storage.DefaultRefreshTokenTTL)
		resp["refresh_token"] = raw
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, resp)
}

// QRLoginPreview GET /api/auth/qr-login/preview?ticket=
// 扫码落地页展示「将以谁的身份登录」（不消费票）。
func (h *Handler) QRLoginPreview(c *gin.Context) {
	ticketID := strings.TrimSpace(c.Query("ticket"))
	if ticketID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ticket is required"})
		return
	}
	t, found, err := h.store.GetQRLoginTicket(ticketID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load ticket"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "二维码无效", "status": "not_found"})
		return
	}
	st := t.EffectiveStatus()
	if st != storage.QRLoginStatusPending {
		c.JSON(http.StatusOK, gin.H{"status": st, "usable": false})
		return
	}
	user, found, err := h.store.GetUser(t.Account)
	if err != nil || !found || user.Banned {
		c.JSON(http.StatusOK, gin.H{"status": "invalid", "usable": false})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":    st,
		"usable":    true,
		"expiresAt": t.ExpiresAt.Format(time.RFC3339),
		"account":   user.Account,
		"username":  user.Username,
		"avatarUrl": user.ResolvedAvatarURL(),
	})
}

// note: EffectiveStatus 已将未过期票视为 pending（可复用）

// QRLoginQRImage GET /api/auth/qr-login/qr.png?ticket=
func (h *Handler) QRLoginQRImage(c *gin.Context) {
	ticketID := strings.TrimSpace(c.Query("ticket"))
	if ticketID == "" {
		c.Status(http.StatusBadRequest)
		return
	}
	t, found, err := h.store.GetQRLoginTicket(ticketID)
	if err != nil || !found || t.EffectiveStatus() != storage.QRLoginStatusPending {
		c.Status(http.StatusNotFound)
		return
	}
	claimURL := publicWebBaseForQR() + "/qr-claim?ticket=" + t.Ticket
	png, err := qrcode.Encode(claimURL, qrcode.Medium, 280)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "image/png", png)
}

// QRLoginRevoke POST /api/auth/qr-login/revoke
func (h *Handler) QRLoginRevoke(c *gin.Context) {
	tok := bearerToken(c.GetHeader("Authorization"))
	if tok == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
		return
	}
	claims, err := h.parseAnyClaims(tok)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}
	var req struct {
		Ticket string `json:"ticket"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Ticket) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ticket is required"})
		return
	}
	if err := h.store.RevokeQRLoginTicket(strings.TrimSpace(req.Ticket), claims.Account); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
