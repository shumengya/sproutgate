package handlers

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"sproutgate-backend/internal/auth"
	"sproutgate-backend/internal/models"
	"sproutgate-backend/internal/storage"
)

// publicIssuerBase OIDC issuer / 端点根地址（无尾斜杠）。
func publicIssuerBase(c *gin.Context) string {
	if b := strings.TrimSpace(os.Getenv("PUBLIC_API_BASE")); b != "" {
		return strings.TrimRight(b, "/")
	}
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := c.Request.Host
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func publicWebBase() string {
	if b := strings.TrimSpace(os.Getenv("PUBLIC_WEB_BASE")); b != "" {
		return strings.TrimRight(b, "/")
	}
	return "http://localhost:5173"
}

func oauthError(c *gin.Context, status int, errCode, desc string) {
	c.JSON(status, gin.H{"error": errCode, "error_description": desc})
}

func oauthTokenError(c *gin.Context, status int, errCode, desc string) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(status, gin.H{"error": errCode, "error_description": desc})
}

// parseAccessClaims 解析 access token（RS256 或遗留 HS256）。
func (h *Handler) parseAccessClaims(token string) (*auth.Claims, error) {
	return auth.RequireAccess(h.store.JWTSecret(), h.store.RSAPublicKey(), h.store.JWTIssuer(), token)
}

func (h *Handler) parseSessionClaims(token string) (*auth.Claims, error) {
	return auth.RequireSession(h.store.JWTSecret(), h.store.RSAPublicKey(), h.store.JWTIssuer(), token)
}

func (h *Handler) parseAnyClaims(token string) (*auth.Claims, error) {
	return auth.ParseFlexible(h.store.JWTSecret(), h.store.RSAPublicKey(), h.store.JWTIssuer(), token)
}

// OAuthLogin POST /oauth/login — 账号密码仅换取短时 session（非 access_token）。
func (h *Handler) OAuthLogin(c *gin.Context) {
	var req struct {
		Account        string `json:"account"`
		Password       string `json:"password"`
		TurnstileToken string `json:"turnstileToken"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		oauthError(c, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	h.store.MaybeSyncRuntimeConfigFromDB()
	req.Account = strings.TrimSpace(req.Account)
	if req.Account == "" || req.Password == "" {
		oauthError(c, http.StatusBadRequest, "invalid_request", "account and password are required")
		return
	}
	if tcfg := h.store.GetTurnstileConfig(); tcfg.Enabled {
		if err := verifyTurnstileToken(c.Request.Context(), tcfg.SecretKey, req.TurnstileToken, c.ClientIP()); err != nil {
			oauthError(c, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
	}
	user, found, err := h.store.GetUser(req.Account)
	if err != nil {
		oauthError(c, http.StatusInternalServerError, "server_error", "failed to load user")
		return
	}
	if !found {
		oauthError(c, http.StatusUnauthorized, "invalid_grant", "invalid credentials")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		oauthError(c, http.StatusUnauthorized, "invalid_grant", "invalid credentials")
		return
	}
	if user.Banned {
		writeBanJSON(c, user.BanReason)
		return
	}
	session, expiresAt, err := h.store.TokenSigner().Generate(auth.TokenInput{
		Account:    user.Account,
		TokenEpoch: user.TokenEpoch,
		TokenUse:   auth.TokenUseSession,
		TTL:        storage.DefaultSessionTokenTTL,
	})
	if err != nil {
		oauthError(c, http.StatusInternalServerError, "server_error", "failed to create session")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"sessionToken": session,
		"expiresAt":    expiresAt.Format(time.RFC3339),
		"tokenType":    "Bearer",
		"user":         user.OwnerPublic(),
	})
}

// OAuthAuthorizeGET GET /oauth/authorize — 校验参数；未登录时跳转前端；首方已登录可自动发 code。
func (h *Handler) OAuthAuthorizeGET(c *gin.Context) {
	q := c.Request.URL.Query()
	clientID := strings.TrimSpace(q.Get("client_id"))
	redirectURI := strings.TrimSpace(q.Get("redirect_uri"))
	responseType := strings.TrimSpace(q.Get("response_type"))
	scopeRaw := strings.TrimSpace(q.Get("scope"))
	state := q.Get("state")
	nonce := strings.TrimSpace(q.Get("nonce"))
	codeChallenge := strings.TrimSpace(q.Get("code_challenge"))
	codeChallengeMethod := strings.TrimSpace(q.Get("code_challenge_method"))
	prompt := strings.TrimSpace(q.Get("prompt"))

	if clientID == "" || redirectURI == "" {
		oauthError(c, http.StatusBadRequest, "invalid_request", "client_id and redirect_uri are required")
		return
	}
	client, found, err := h.store.GetOAuthClient(clientID)
	if err != nil {
		oauthError(c, http.StatusInternalServerError, "server_error", "failed to load client")
		return
	}
	if !found || !client.Enabled {
		oauthError(c, http.StatusBadRequest, "invalid_client", "unknown or disabled client")
		return
	}
	if !storage.ClientAllowsRedirect(client, redirectURI) {
		oauthError(c, http.StatusBadRequest, "invalid_request", "redirect_uri is not registered")
		return
	}
	// 此后错误尽量带回 redirect_uri
	redirectErr := func(errCode, desc string) {
		u, _ := url.Parse(redirectURI)
		qv := u.Query()
		qv.Set("error", errCode)
		if desc != "" {
			qv.Set("error_description", desc)
		}
		if state != "" {
			qv.Set("state", state)
		}
		u.RawQuery = qv.Encode()
		u.Fragment = ""
		c.Redirect(http.StatusFound, u.String())
	}

	if responseType != "code" {
		redirectErr("unsupported_response_type", "only response_type=code is supported")
		return
	}
	if client.IsPublic {
		if codeChallenge == "" || !strings.EqualFold(codeChallengeMethod, "S256") {
			redirectErr("invalid_request", "public clients require PKCE S256")
			return
		}
	} else if codeChallenge != "" && codeChallengeMethod != "" && !strings.EqualFold(codeChallengeMethod, "S256") {
		redirectErr("invalid_request", "only S256 code_challenge_method is supported")
		return
	}

	requested := storage.ParseScopeString(scopeRaw)
	if len(requested) == 0 {
		requested = storage.ParseScopeString(storage.DefaultOIDCScopes)
	}
	scopes := storage.IntersectScopes(requested, client.Scopes)
	if len(scopes) == 0 {
		redirectErr("invalid_scope", "no permitted scopes")
		return
	}

	// 尝试 session / access Bearer（已登录用户）
	sessionTok := bearerToken(c.GetHeader("Authorization"))
	if sessionTok == "" {
		sessionTok = strings.TrimSpace(q.Get("session_token"))
	}
	var account string
	var epoch int64
	var authTime time.Time
	if sessionTok != "" {
		claims, err := h.parseAnyClaims(sessionTok)
		if err == nil && (claims.IsSessionToken() || claims.IsAccessToken()) {
			user, found, uerr := h.store.GetUser(claims.Account)
			if uerr == nil && found && !user.Banned && claims.TokenEpoch == user.TokenEpoch {
				account = user.Account
				epoch = user.TokenEpoch
				if claims.IssuedAt != nil {
					authTime = claims.IssuedAt.Time
				} else {
					authTime = time.Now()
				}
			}
		}
	}

	if account == "" || prompt == "login" {
		// 跳转统一登录前端，保留全部 OAuth 查询参数
		front := publicWebBase() + "/authorize?" + q.Encode()
		c.Redirect(http.StatusFound, front)
		return
	}

	// 首方客户端自动同意并发 code
	if client.IsFirstParty {
		code, err := h.issueAuthorizationCode(client, account, redirectURI, scopes, nonce, codeChallenge, codeChallengeMethod, authTime, epoch)
		if err != nil {
			redirectErr("server_error", "failed to issue code")
			return
		}
		u, _ := url.Parse(redirectURI)
		qv := u.Query()
		qv.Set("code", code)
		if state != "" {
			qv.Set("state", state)
		}
		u.RawQuery = qv.Encode()
		u.Fragment = ""
		c.Redirect(http.StatusFound, u.String())
		return
	}

	// 非首方：仍引导到前端同意页
	front := publicWebBase() + "/authorize?" + q.Encode()
	c.Redirect(http.StatusFound, front)
}

// OAuthAuthorizeDecisionRequest POST /oauth/authorize
type OAuthAuthorizeDecisionRequest struct {
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	ResponseType        string `json:"response_type"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Decision            string `json:"decision"` // allow | deny
	SessionToken        string `json:"session_token"`
}

// OAuthAuthorizePOST 用户同意/拒绝后签发 code 或 error redirect。
func (h *Handler) OAuthAuthorizePOST(c *gin.Context) {
	var req OAuthAuthorizeDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		oauthError(c, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	req.ClientID = strings.TrimSpace(req.ClientID)
	req.RedirectURI = strings.TrimSpace(req.RedirectURI)
	req.ResponseType = strings.TrimSpace(req.ResponseType)
	if req.ResponseType == "" {
		req.ResponseType = "code"
	}
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	if decision == "" {
		decision = "allow"
	}

	sessionTok := strings.TrimSpace(req.SessionToken)
	if sessionTok == "" {
		sessionTok = bearerToken(c.GetHeader("Authorization"))
	}
	if sessionTok == "" {
		oauthError(c, http.StatusUnauthorized, "login_required", "session required")
		return
	}
	claims, err := h.parseAnyClaims(sessionTok)
	if err != nil || (!claims.IsSessionToken() && !claims.IsAccessToken()) {
		oauthError(c, http.StatusUnauthorized, "login_required", "invalid session")
		return
	}
	user, found, err := h.store.GetUser(claims.Account)
	if err != nil || !found {
		oauthError(c, http.StatusUnauthorized, "login_required", "user not found")
		return
	}
	if user.Banned {
		writeBanJSON(c, user.BanReason)
		return
	}
	if claims.TokenEpoch != user.TokenEpoch {
		oauthError(c, http.StatusUnauthorized, "login_required", "session revoked")
		return
	}

	client, found, err := h.store.GetOAuthClient(req.ClientID)
	if err != nil {
		oauthError(c, http.StatusInternalServerError, "server_error", "failed to load client")
		return
	}
	if !found || !client.Enabled {
		oauthError(c, http.StatusBadRequest, "invalid_client", "unknown or disabled client")
		return
	}
	if !storage.ClientAllowsRedirect(client, req.RedirectURI) {
		oauthError(c, http.StatusBadRequest, "invalid_request", "redirect_uri is not registered")
		return
	}

	buildRedirect := func(vals url.Values) string {
		u, _ := url.Parse(req.RedirectURI)
		// 合并已有 query
		existing := u.Query()
		for k, vs := range vals {
			for _, v := range vs {
				existing.Set(k, v)
			}
		}
		u.RawQuery = existing.Encode()
		u.Fragment = ""
		return u.String()
	}

	if decision == "deny" {
		v := url.Values{}
		v.Set("error", "access_denied")
		v.Set("error_description", "resource_owner_denied")
		if req.State != "" {
			v.Set("state", req.State)
		}
		c.JSON(http.StatusOK, gin.H{"redirect_to": buildRedirect(v)})
		return
	}

	if req.ResponseType != "code" {
		v := url.Values{}
		v.Set("error", "unsupported_response_type")
		if req.State != "" {
			v.Set("state", req.State)
		}
		c.JSON(http.StatusOK, gin.H{"redirect_to": buildRedirect(v)})
		return
	}
	if client.IsPublic {
		if req.CodeChallenge == "" || !strings.EqualFold(req.CodeChallengeMethod, "S256") {
			oauthError(c, http.StatusBadRequest, "invalid_request", "public clients require PKCE S256")
			return
		}
	}

	requested := storage.ParseScopeString(req.Scope)
	if len(requested) == 0 {
		requested = storage.ParseScopeString(storage.DefaultOIDCScopes)
	}
	scopes := storage.IntersectScopes(requested, client.Scopes)
	if len(scopes) == 0 {
		oauthError(c, http.StatusBadRequest, "invalid_scope", "no permitted scopes")
		return
	}

	authTime := time.Now()
	if claims.IssuedAt != nil {
		authTime = claims.IssuedAt.Time
	}
	code, err := h.issueAuthorizationCode(client, user.Account, req.RedirectURI, scopes, req.Nonce, req.CodeChallenge, req.CodeChallengeMethod, authTime, user.TokenEpoch)
	if err != nil {
		oauthError(c, http.StatusInternalServerError, "server_error", "failed to issue code")
		return
	}

	// 应用接入记录
	if cid, ok := models.NormalizeAuthClientID(client.ClientID); ok {
		_, _ = h.store.RecordAuthClient(user.Account, cid, client.Name)
	}

	v := url.Values{}
	v.Set("code", code)
	if req.State != "" {
		v.Set("state", req.State)
	}
	c.JSON(http.StatusOK, gin.H{"redirect_to": buildRedirect(v)})
}

func (h *Handler) issueAuthorizationCode(
	client storage.OAuthClient,
	account, redirectURI string,
	scopes []string,
	nonce, challenge, method string,
	authTime time.Time,
	_ int64,
) (string, error) {
	code, err := auth.RandomURLToken(32)
	if err != nil {
		return "", err
	}
	m := strings.TrimSpace(method)
	if m == "" && challenge != "" {
		m = "S256"
	}
	err = h.store.CreateAuthorizationCode(storage.AuthorizationCode{
		Code:                code,
		ClientID:            client.ClientID,
		Account:             account,
		RedirectURI:         redirectURI,
		Scopes:              scopes,
		Nonce:               strings.TrimSpace(nonce),
		CodeChallenge:       strings.TrimSpace(challenge),
		CodeChallengeMethod: m,
		AuthTime:            authTime,
		ExpiresAt:           time.Now().Add(storage.DefaultOAuthCodeTTL),
	})
	return code, err
}

// OAuthToken POST /oauth/token
func (h *Handler) OAuthToken(c *gin.Context) {
	// 支持 form 与 JSON
	grantType := ""
	clientID := ""
	clientSecret := ""
	code := ""
	redirectURI := ""
	codeVerifier := ""
	refreshToken := ""
	scopeRaw := ""

	ct := c.ContentType()
	if strings.Contains(ct, "application/json") {
		var body map[string]string
		_ = c.ShouldBindJSON(&body)
		grantType = body["grant_type"]
		clientID = body["client_id"]
		clientSecret = body["client_secret"]
		code = body["code"]
		redirectURI = body["redirect_uri"]
		codeVerifier = body["code_verifier"]
		refreshToken = body["refresh_token"]
		scopeRaw = body["scope"]
	} else {
		grantType = c.PostForm("grant_type")
		clientID = c.PostForm("client_id")
		clientSecret = c.PostForm("client_secret")
		code = c.PostForm("code")
		redirectURI = c.PostForm("redirect_uri")
		codeVerifier = c.PostForm("code_verifier")
		refreshToken = c.PostForm("refresh_token")
		scopeRaw = c.PostForm("scope")
	}

	// client_secret_basic
	if authz := c.GetHeader("Authorization"); strings.HasPrefix(strings.ToLower(authz), "basic ") {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(authz[6:]))
		if err == nil {
			parts := strings.SplitN(string(raw), ":", 2)
			if len(parts) == 2 {
				if clientID == "" {
					clientID = parts[0]
				}
				if clientSecret == "" {
					clientSecret = parts[1]
				}
			}
		}
	}

	clientID = strings.TrimSpace(clientID)
	grantType = strings.TrimSpace(grantType)
	if clientID == "" || grantType == "" {
		oauthTokenError(c, http.StatusBadRequest, "invalid_request", "client_id and grant_type are required")
		return
	}
	client, found, err := h.store.GetOAuthClient(clientID)
	if err != nil {
		oauthTokenError(c, http.StatusInternalServerError, "server_error", "failed to load client")
		return
	}
	if !found || !client.Enabled {
		oauthTokenError(c, http.StatusUnauthorized, "invalid_client", "unknown or disabled client")
		return
	}
	if !client.IsPublic {
		if !h.store.VerifyOAuthClientSecret(client, clientSecret) {
			oauthTokenError(c, http.StatusUnauthorized, "invalid_client", "invalid client credentials")
			return
		}
	}

	switch grantType {
	case "authorization_code":
		h.tokenAuthorizationCode(c, client, code, redirectURI, codeVerifier)
	case "refresh_token":
		h.tokenRefresh(c, client, refreshToken, scopeRaw)
	default:
		oauthTokenError(c, http.StatusBadRequest, "unsupported_grant_type", "supported: authorization_code, refresh_token")
	}
}

func (h *Handler) tokenAuthorizationCode(c *gin.Context, client storage.OAuthClient, code, redirectURI, codeVerifier string) {
	code = strings.TrimSpace(code)
	redirectURI = strings.TrimSpace(redirectURI)
	if code == "" || redirectURI == "" {
		oauthTokenError(c, http.StatusBadRequest, "invalid_request", "code and redirect_uri are required")
		return
	}
	ac, err := h.store.ConsumeAuthorizationCode(code, client.ClientID, redirectURI)
	if err != nil {
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "authorization code invalid or expired")
		return
	}
	if ac.CodeChallenge != "" {
		if !strings.EqualFold(ac.CodeChallengeMethod, "S256") {
			oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "unsupported PKCE method")
			return
		}
		if err := auth.VerifyPKCES256(codeVerifier, ac.CodeChallenge); err != nil {
			oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "pkce verification failed")
			return
		}
	} else if client.IsPublic {
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "pkce required")
		return
	}

	user, found, err := h.store.GetUser(ac.Account)
	if err != nil || !found {
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "user not found")
		return
	}
	if user.Banned {
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "account is banned")
		return
	}

	h.writeTokenResponse(c, client, user, ac.Scopes, ac.Nonce, ac.AuthTime, "")
}

func (h *Handler) tokenRefresh(c *gin.Context, client storage.OAuthClient, refreshRaw, scopeRaw string) {
	refreshRaw = strings.TrimSpace(refreshRaw)
	if refreshRaw == "" {
		oauthTokenError(c, http.StatusBadRequest, "invalid_request", "refresh_token is required")
		return
	}
	row, err := h.store.LookupRefreshToken(refreshRaw)
	if err != nil {
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "refresh token invalid or expired")
		return
	}
	if row.ClientID != client.ClientID {
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "refresh token client mismatch")
		return
	}
	user, found, err := h.store.GetUser(row.Account)
	if err != nil || !found {
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "user not found")
		return
	}
	if user.Banned || row.TokenEpoch != user.TokenEpoch {
		_ = h.store.RevokeRefreshToken(refreshRaw)
		oauthTokenError(c, http.StatusBadRequest, "invalid_grant", "token revoked")
		return
	}
	scopes := []string(row.Scopes)
	if req := storage.ParseScopeString(scopeRaw); len(req) > 0 {
		scopes = storage.IntersectScopes(req, scopes)
		if len(scopes) == 0 {
			oauthTokenError(c, http.StatusBadRequest, "invalid_scope", "requested scope exceeds granted")
			return
		}
	}
	h.writeTokenResponse(c, client, user, scopes, "", time.Now(), refreshRaw)
}

func (h *Handler) writeTokenResponse(
	c *gin.Context,
	client storage.OAuthClient,
	user models.UserRecord,
	scopes []string,
	nonce string,
	authTime time.Time,
	oldRefresh string,
) {
	scopeStr := storage.JoinScopes(scopes)
	access, _, err := h.store.TokenSigner().Generate(auth.TokenInput{
		Account:    user.Account,
		TokenEpoch: user.TokenEpoch,
		TokenUse:   auth.TokenUseAccess,
		ClientID:   client.ClientID,
		Scope:      scopeStr,
		Audience:   []string{client.ClientID},
		TTL:        storage.DefaultAccessTokenTTL,
	})
	if err != nil {
		oauthTokenError(c, http.StatusInternalServerError, "server_error", "failed to mint access_token")
		return
	}

	resp := gin.H{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   int(storage.DefaultAccessTokenTTL.Seconds()),
		"scope":        scopeStr,
	}

	// refresh
	wantRefresh := false
	for _, s := range scopes {
		if s == "offline_access" {
			wantRefresh = true
			break
		}
	}
	if wantRefresh {
		raw, err := auth.RandomURLToken(48)
		if err == nil {
			if oldRefresh != "" {
				_ = h.store.RotateRefreshToken(oldRefresh, raw, client.ClientID, user.Account, scopes, user.TokenEpoch, storage.DefaultRefreshTokenTTL)
			} else {
				_ = h.store.SaveRefreshToken(raw, client.ClientID, user.Account, scopes, user.TokenEpoch, storage.DefaultRefreshTokenTTL)
			}
			resp["refresh_token"] = raw
		}
	}

	// id_token
	includeOpenID := false
	includeProfile := false
	includeEmail := false
	for _, s := range scopes {
		switch s {
		case "openid":
			includeOpenID = true
		case "profile":
			includeProfile = true
		case "email":
			includeEmail = true
		}
	}
	if includeOpenID {
		idTok, err := h.store.TokenSigner().SignIDToken(auth.IDTokenInput{
			Subject:           user.Account,
			Audience:          client.ClientID,
			Nonce:             nonce,
			AuthTime:          authTime,
			Name:              user.Username,
			PreferredUsername: user.Username,
			Picture:           user.AvatarURL,
			Email:             user.Email,
			EmailVerified:     user.Email != "",
			IncludeProfile:    includeProfile,
			IncludeEmail:      includeEmail,
			AccessToken:       access,
			TTL:               storage.DefaultIDTokenTTL,
		})
		if err == nil {
			resp["id_token"] = idTok
		}
	}

	if cid, ok := models.NormalizeAuthClientID(client.ClientID); ok {
		_, _ = h.store.RecordAuthClient(user.Account, cid, client.Name)
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusOK, resp)
}

// OAuthRevoke POST /oauth/revoke
func (h *Handler) OAuthRevoke(c *gin.Context) {
	token := ""
	clientID := ""
	clientSecret := ""
	if strings.Contains(c.ContentType(), "application/json") {
		var body map[string]string
		_ = c.ShouldBindJSON(&body)
		token = body["token"]
		clientID = body["client_id"]
		clientSecret = body["client_secret"]
	} else {
		token = c.PostForm("token")
		clientID = c.PostForm("client_id")
		clientSecret = c.PostForm("client_secret")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		oauthError(c, http.StatusBadRequest, "invalid_request", "token is required")
		return
	}
	// RFC 7009: 无效 token 仍返回 200
	if clientID != "" {
		if client, found, err := h.store.GetOAuthClient(clientID); err == nil && found && !client.IsPublic {
			if !h.store.VerifyOAuthClientSecret(client, clientSecret) {
				oauthError(c, http.StatusUnauthorized, "invalid_client", "invalid client credentials")
				return
			}
		}
	}
	_ = h.store.RevokeRefreshToken(token)
	c.Status(http.StatusOK)
}

// OAuthUserInfo GET /oauth/userinfo
func (h *Handler) OAuthUserInfo(c *gin.Context) {
	tok := bearerToken(c.GetHeader("Authorization"))
	if tok == "" {
		c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		oauthError(c, http.StatusUnauthorized, "invalid_token", "missing bearer token")
		return
	}
	claims, err := h.parseAccessClaims(tok)
	if err != nil {
		c.Header("WWW-Authenticate", `Bearer error="invalid_token"`)
		oauthError(c, http.StatusUnauthorized, "invalid_token", "invalid access token")
		return
	}
	user, found, err := h.store.GetUser(claims.Account)
	if err != nil || !found {
		oauthError(c, http.StatusUnauthorized, "invalid_token", "user not found")
		return
	}
	if user.Banned || claims.TokenEpoch != user.TokenEpoch {
		oauthError(c, http.StatusUnauthorized, "invalid_token", "token revoked")
		return
	}
	scopes := storage.ParseScopeString(claims.Scope)
	out := gin.H{"sub": user.Account}
	has := func(s string) bool {
		for _, x := range scopes {
			if x == s {
				return true
			}
		}
		// 无 scope 声明的遗留 token：返回基本资料
		return len(scopes) == 0
	}
	if has("profile") {
		out["name"] = user.Username
		out["preferred_username"] = user.Username
		out["picture"] = user.AvatarURL
		out["profile"] = user.WebsiteURL
		out["updated_at"] = user.UpdatedAt
	}
	if has("email") {
		out["email"] = user.Email
		out["email_verified"] = user.Email != ""
	}
	c.JSON(http.StatusOK, out)
}
