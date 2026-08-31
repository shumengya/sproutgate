package storage

import (
	"crypto/rsa"
	"errors"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"sproutgate-backend/internal/auth"
	"sproutgate-backend/internal/models"
)

const (
	PortalClientID           = "sproutgate-web"
	DefaultOAuthCodeTTL      = 5 * time.Minute
	DefaultAccessTokenTTL    = 2 * time.Hour
	DefaultSessionTokenTTL   = 30 * time.Minute
	DefaultIDTokenTTL        = time.Hour
	DefaultRefreshTokenTTL   = 30 * 24 * time.Hour
	DefaultOIDCScopes        = "openid profile email offline_access"
)

// OAuthClient 领域模型。
type OAuthClient struct {
	ClientID         string   `json:"clientId"`
	Name             string   `json:"name"`
	RedirectURIs     []string `json:"redirectUris"`
	GrantTypes       []string `json:"grantTypes"`
	ResponseTypes    []string `json:"responseTypes"`
	Scopes           []string `json:"scopes"`
	IsPublic         bool     `json:"isPublic"`
	IsFirstParty     bool     `json:"isFirstParty"`
	Enabled          bool     `json:"enabled"`
	HasClientSecret  bool     `json:"hasClientSecret"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
	// ClientSecretHash 不对外序列化（管理端内部用）
	ClientSecretHash string `json:"-"`
}

// AuthorizationCode 内存视图。
type AuthorizationCode struct {
	Code                string
	ClientID            string
	Account             string
	RedirectURI         string
	Scopes              []string
	Nonce               string
	CodeChallenge       string
	CodeChallengeMethod string
	AuthTime            time.Time
	ExpiresAt           time.Time
	UsedAt              string
}

func dbClientToModel(d DBOAuthClient) OAuthClient {
	return OAuthClient{
		ClientID:         d.ClientID,
		Name:             d.Name,
		RedirectURIs:     []string(d.RedirectURIs),
		GrantTypes:       []string(d.GrantTypes),
		ResponseTypes:    []string(d.ResponseTypes),
		Scopes:           []string(d.Scopes),
		IsPublic:         d.IsPublic,
		IsFirstParty:     d.IsFirstParty,
		Enabled:          d.Enabled,
		HasClientSecret:  strings.TrimSpace(d.ClientSecretHash) != "",
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
		ClientSecretHash: d.ClientSecretHash,
	}
}

// ─── OIDC RSA 密钥 ───────────────────────────────────────────────────────────

func (s *Store) loadOrCreateOIDCKeys() error {
	var mat auth.OIDCKeyMaterial
	found, err := s.getConfig("oidc_keys", &mat)
	if err != nil {
		return err
	}
	if !found || strings.TrimSpace(mat.PrivatePEM) == "" {
		generated, key, genErr := auth.GenerateRSAKey()
		if genErr != nil {
			return genErr
		}
		mat = *generated
		if err := s.setConfig("oidc_keys", mat); err != nil {
			return err
		}
		s.rsaPrivateKey = key
		s.oidcKeyID = mat.KeyID
		return nil
	}
	key, err := auth.ParseRSAPrivateKey(mat.PrivatePEM)
	if err != nil {
		// 损坏则重新生成
		generated, newKey, genErr := auth.GenerateRSAKey()
		if genErr != nil {
			return genErr
		}
		mat = *generated
		if err := s.setConfig("oidc_keys", mat); err != nil {
			return err
		}
		s.rsaPrivateKey = newKey
		s.oidcKeyID = mat.KeyID
		return nil
	}
	s.rsaPrivateKey = key
	s.oidcKeyID = mat.KeyID
	return nil
}

func (s *Store) RSAPublicKey() *rsa.PublicKey {
	return auth.PublicKeyFromPrivate(s.rsaPrivateKey)
}

func (s *Store) RSAPrivateKey() *rsa.PrivateKey {
	return s.rsaPrivateKey
}

func (s *Store) OIDCKeyID() string {
	return s.oidcKeyID
}

func (s *Store) TokenSigner() *auth.Signer {
	return &auth.Signer{
		PrivateKey: s.rsaPrivateKey,
		KeyID:      s.oidcKeyID,
		// 与 ParseFlexible / OIDC discovery 一致：有 PUBLIC_API_BASE 时用它，否则用 auth.issuer
		Issuer: s.JWTIssuer(),
	}
}

// ─── Portal client seed ──────────────────────────────────────────────────────

func defaultPortalRedirectURIs() []string {
	uris := []string{
		"http://localhost:5173/oauth/callback",
		"http://127.0.0.1:5173/oauth/callback",
	}
	if b := strings.TrimSpace(os.Getenv("PUBLIC_WEB_BASE")); b != "" {
		b = strings.TrimRight(b, "/")
		uris = append(uris, b+"/oauth/callback")
	}
	// 生产默认前端
	uris = append(uris, "https://auth.example.com/oauth/callback")
	return uniqueStrings(uris)
}

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func (s *Store) ensurePortalOAuthClient() error {
	var row DBOAuthClient
	err := s.db.First(&row, "client_id = ?", PortalClientID).Error
	now := models.NowISO()
	scopes := strings.Fields(DefaultOIDCScopes)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row = DBOAuthClient{
			ClientID:      PortalClientID,
			Name:          "本站用户中心",
			RedirectURIs:  StringSlice(defaultPortalRedirectURIs()),
			GrantTypes:    StringSlice{"authorization_code", "refresh_token"},
			ResponseTypes: StringSlice{"code"},
			Scopes:        StringSlice(scopes),
			IsPublic:      true,
			IsFirstParty:  true,
			Enabled:       true,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		return s.db.Create(&row).Error
	}
	if err != nil {
		return err
	}
	// 合并默认 redirect，避免本地开发漏配
	merged := uniqueStrings(append([]string(row.RedirectURIs), defaultPortalRedirectURIs()...))
	row.RedirectURIs = StringSlice(merged)
	if len(row.Scopes) == 0 {
		row.Scopes = StringSlice(scopes)
	}
	// 统一门户展示名（避免历史种子文案怪异）
	if strings.TrimSpace(row.Name) == "" || row.Name == "萌芽统一账户门户" {
		row.Name = "本站用户中心"
	}
	row.IsPublic = true
	row.IsFirstParty = true
	row.Enabled = true
	row.UpdatedAt = now
	return s.db.Save(&row).Error
}

const MengyaStoreClientID = "mengyastore-web"

func defaultMengyaStoreRedirectURIs() []string {
	return uniqueStrings([]string{
		"http://localhost:5173/auth/callback",
		"http://127.0.0.1:5173/auth/callback",
		"http://localhost:5174/auth/callback",
		"http://127.0.0.1:5174/auth/callback",
		"https://store.example.com/auth/callback",
		"https://store.smyhub.com/auth/callback",
	})
}

// ensureMengyaStoreOAuthClient 预置萌芽小店公开客户端（PKCE），合并常用回调地址。
func (s *Store) ensureMengyaStoreOAuthClient() error {
	var row DBOAuthClient
	err := s.db.First(&row, "client_id = ?", MengyaStoreClientID).Error
	now := models.NowISO()
	scopes := strings.Fields(DefaultOIDCScopes)
	defaults := defaultMengyaStoreRedirectURIs()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row = DBOAuthClient{
			ClientID:      MengyaStoreClientID,
			Name:          "萌芽小店",
			RedirectURIs:  StringSlice(defaults),
			GrantTypes:    StringSlice{"authorization_code", "refresh_token"},
			ResponseTypes: StringSlice{"code"},
			Scopes:        StringSlice(scopes),
			IsPublic:      true,
			IsFirstParty:  true,
			Enabled:       true,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		return s.db.Create(&row).Error
	}
	if err != nil {
		return err
	}
	merged := uniqueStrings(append([]string(row.RedirectURIs), defaults...))
	row.RedirectURIs = StringSlice(merged)
	if len(row.Scopes) == 0 {
		row.Scopes = StringSlice(scopes)
	}
	if strings.TrimSpace(row.Name) == "" {
		row.Name = "萌芽小店"
	}
	row.IsPublic = true
	row.Enabled = true
	row.UpdatedAt = now
	return s.db.Save(&row).Error
}

// ─── OAuth clients CRUD ──────────────────────────────────────────────────────

func (s *Store) ListOAuthClients() ([]OAuthClient, error) {
	var rows []DBOAuthClient
	if err := s.db.Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OAuthClient, 0, len(rows))
	for _, r := range rows {
		out = append(out, dbClientToModel(r))
	}
	return out, nil
}

func (s *Store) GetOAuthClient(clientID string) (OAuthClient, bool, error) {
	var row DBOAuthClient
	err := s.db.First(&row, "client_id = ?", strings.TrimSpace(clientID)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return OAuthClient{}, false, nil
	}
	if err != nil {
		return OAuthClient{}, false, err
	}
	return dbClientToModel(row), true, nil
}

// CreateOAuthClient 创建客户端。机密客户端传入 plaintext secret 并返回同一 secret；公开客户端 secret 空。
func (s *Store) CreateOAuthClient(c OAuthClient, plaintextSecret string) (OAuthClient, error) {
	id, ok := models.NormalizeAuthClientID(c.ClientID)
	if !ok {
		// 允许更宽松：与 OAuth client_id 常见字符一致
		id = strings.TrimSpace(c.ClientID)
		if id == "" || len(id) > 128 {
			return OAuthClient{}, errors.New("invalid client_id")
		}
	}
	if _, found, err := s.GetOAuthClient(id); err != nil {
		return OAuthClient{}, err
	} else if found {
		return OAuthClient{}, errors.New("client_id already exists")
	}
	now := models.NowISO()
	hash := ""
	if !c.IsPublic {
		sec := strings.TrimSpace(plaintextSecret)
		if sec == "" {
			raw, err := auth.RandomURLToken(32)
			if err != nil {
				return OAuthClient{}, err
			}
			sec = raw
			plaintextSecret = sec
		}
		b, err := bcrypt.GenerateFromPassword([]byte(sec), bcrypt.DefaultCost)
		if err != nil {
			return OAuthClient{}, err
		}
		hash = string(b)
	}
	if len(c.GrantTypes) == 0 {
		c.GrantTypes = []string{"authorization_code", "refresh_token"}
	}
	if len(c.ResponseTypes) == 0 {
		c.ResponseTypes = []string{"code"}
	}
	if len(c.Scopes) == 0 {
		c.Scopes = strings.Fields(DefaultOIDCScopes)
	}
	row := DBOAuthClient{
		ClientID:         id,
		ClientSecretHash: hash,
		Name:             strings.TrimSpace(c.Name),
		RedirectURIs:     StringSlice(uniqueStrings(c.RedirectURIs)),
		GrantTypes:       StringSlice(c.GrantTypes),
		ResponseTypes:    StringSlice(c.ResponseTypes),
		Scopes:           StringSlice(c.Scopes),
		IsPublic:         c.IsPublic,
		IsFirstParty:     c.IsFirstParty,
		Enabled:          true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if row.Name == "" {
		row.Name = id
	}
	if err := s.db.Create(&row).Error; err != nil {
		return OAuthClient{}, err
	}
	out := dbClientToModel(row)
	return out, nil
}

func (s *Store) UpdateOAuthClient(clientID string, patch OAuthClient) (OAuthClient, error) {
	var row DBOAuthClient
	if err := s.db.First(&row, "client_id = ?", clientID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return OAuthClient{}, os.ErrNotExist
		}
		return OAuthClient{}, err
	}
	if strings.TrimSpace(patch.Name) != "" {
		row.Name = strings.TrimSpace(patch.Name)
	}
	if patch.RedirectURIs != nil {
		row.RedirectURIs = StringSlice(uniqueStrings(patch.RedirectURIs))
	}
	if patch.GrantTypes != nil {
		row.GrantTypes = StringSlice(patch.GrantTypes)
	}
	if patch.ResponseTypes != nil {
		row.ResponseTypes = StringSlice(patch.ResponseTypes)
	}
	if patch.Scopes != nil {
		row.Scopes = StringSlice(patch.Scopes)
	}
	// Enabled / public flags from patch always applied when updating via admin
	row.Enabled = patch.Enabled
	if !row.IsFirstParty {
		row.IsPublic = patch.IsPublic
	}
	row.UpdatedAt = models.NowISO()
	if err := s.db.Save(&row).Error; err != nil {
		return OAuthClient{}, err
	}
	return dbClientToModel(row), nil
}

func (s *Store) DeleteOAuthClient(clientID string) error {
	client, found, err := s.GetOAuthClient(clientID)
	if err != nil {
		return err
	}
	if !found {
		return os.ErrNotExist
	}
	if client.IsFirstParty {
		return errors.New("cannot delete first-party client")
	}
	return s.db.Delete(&DBOAuthClient{}, "client_id = ?", clientID).Error
}

func (s *Store) RotateOAuthClientSecret(clientID string) (plaintext string, err error) {
	var row DBOAuthClient
	if err := s.db.First(&row, "client_id = ?", clientID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", os.ErrNotExist
		}
		return "", err
	}
	if row.IsPublic {
		return "", errors.New("public clients have no secret")
	}
	sec, err := auth.RandomURLToken(32)
	if err != nil {
		return "", err
	}
	b, err := bcrypt.GenerateFromPassword([]byte(sec), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	row.ClientSecretHash = string(b)
	row.UpdatedAt = models.NowISO()
	if err := s.db.Save(&row).Error; err != nil {
		return "", err
	}
	return sec, nil
}

func (s *Store) VerifyOAuthClientSecret(client OAuthClient, secret string) bool {
	if client.IsPublic {
		return true
	}
	if client.ClientSecretHash == "" || strings.TrimSpace(secret) == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(client.ClientSecretHash), []byte(secret)) == nil
}

// ClientAllowsRedirect 精确匹配 redirect_uri。
func ClientAllowsRedirect(client OAuthClient, redirectURI string) bool {
	want := strings.TrimSpace(redirectURI)
	if want == "" {
		return false
	}
	for _, u := range client.RedirectURIs {
		if strings.TrimSpace(u) == want {
			return true
		}
	}
	return false
}

// IntersectScopes 请求 scope 与客户端允许集合的交集（保序）。
func IntersectScopes(requested []string, allowed []string) []string {
	allow := map[string]struct{}{}
	for _, s := range allowed {
		s = strings.TrimSpace(s)
		if s != "" {
			allow[s] = struct{}{}
		}
	}
	out := make([]string, 0, len(requested))
	seen := map[string]struct{}{}
	for _, s := range requested {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := allow[s]; !ok {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func ParseScopeString(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Fields(raw)
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, p := range parts {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

func JoinScopes(scopes []string) string {
	return strings.Join(scopes, " ")
}

// ─── Authorization codes ─────────────────────────────────────────────────────

func (s *Store) CreateAuthorizationCode(code AuthorizationCode) error {
	if code.Code == "" || code.ClientID == "" || code.Account == "" {
		return errors.New("invalid authorization code")
	}
	authTime := code.AuthTime
	if authTime.IsZero() {
		authTime = time.Now()
	}
	exp := code.ExpiresAt
	if exp.IsZero() {
		exp = time.Now().Add(DefaultOAuthCodeTTL)
	}
	row := DBOAuthAuthorizationCode{
		Code:                code.Code,
		ClientID:            code.ClientID,
		Account:             code.Account,
		RedirectURI:         code.RedirectURI,
		Scopes:              StringSlice(code.Scopes),
		Nonce:               code.Nonce,
		CodeChallenge:       code.CodeChallenge,
		CodeChallengeMethod: code.CodeChallengeMethod,
		AuthTime:            authTime.UTC().Format(time.RFC3339),
		ExpiresAt:           exp.UTC().Format(time.RFC3339),
		CreatedAt:           models.NowISO(),
	}
	return s.db.Create(&row).Error
}

// ConsumeAuthorizationCode 校验并标记已用；成功返回 code 详情。
func (s *Store) ConsumeAuthorizationCode(codeStr, clientID, redirectURI string) (AuthorizationCode, error) {
	var row DBOAuthAuthorizationCode
	err := s.db.First(&row, "code = ?", codeStr).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AuthorizationCode{}, errors.New("invalid_grant")
	}
	if err != nil {
		return AuthorizationCode{}, err
	}
	if row.UsedAt != "" {
		return AuthorizationCode{}, errors.New("invalid_grant")
	}
	if row.ClientID != clientID {
		return AuthorizationCode{}, errors.New("invalid_grant")
	}
	if strings.TrimSpace(row.RedirectURI) != strings.TrimSpace(redirectURI) {
		return AuthorizationCode{}, errors.New("invalid_grant")
	}
	exp, err := time.Parse(time.RFC3339, row.ExpiresAt)
	if err != nil || time.Now().After(exp) {
		return AuthorizationCode{}, errors.New("invalid_grant")
	}
	now := models.NowISO()
	if err := s.db.Model(&row).Update("used_at", now).Error; err != nil {
		return AuthorizationCode{}, err
	}
	authTime, _ := time.Parse(time.RFC3339, row.AuthTime)
	return AuthorizationCode{
		Code:                row.Code,
		ClientID:            row.ClientID,
		Account:             row.Account,
		RedirectURI:         row.RedirectURI,
		Scopes:              []string(row.Scopes),
		Nonce:               row.Nonce,
		CodeChallenge:       row.CodeChallenge,
		CodeChallengeMethod: row.CodeChallengeMethod,
		AuthTime:            authTime,
		ExpiresAt:           exp,
		UsedAt:              now,
	}, nil
}

// ─── Refresh tokens ──────────────────────────────────────────────────────────

func (s *Store) SaveRefreshToken(rawToken, clientID, account string, scopes []string, epoch int64, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = DefaultRefreshTokenTTL
	}
	row := DBOAuthRefreshToken{
		TokenHash:  auth.HashToken(rawToken),
		ClientID:   clientID,
		Account:    account,
		Scopes:     StringSlice(scopes),
		TokenEpoch: epoch,
		ExpiresAt:  time.Now().Add(ttl).UTC().Format(time.RFC3339),
		CreatedAt:  models.NowISO(),
	}
	return s.db.Create(&row).Error
}

func (s *Store) LookupRefreshToken(rawToken string) (DBOAuthRefreshToken, error) {
	var row DBOAuthRefreshToken
	err := s.db.First(&row, "token_hash = ?", auth.HashToken(rawToken)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DBOAuthRefreshToken{}, errors.New("invalid_grant")
	}
	if err != nil {
		return DBOAuthRefreshToken{}, err
	}
	if row.RevokedAt != "" {
		return DBOAuthRefreshToken{}, errors.New("invalid_grant")
	}
	exp, err := time.Parse(time.RFC3339, row.ExpiresAt)
	if err != nil || time.Now().After(exp) {
		return DBOAuthRefreshToken{}, errors.New("invalid_grant")
	}
	return row, nil
}

func (s *Store) RevokeRefreshToken(rawToken string) error {
	now := models.NowISO()
	res := s.db.Model(&DBOAuthRefreshToken{}).
		Where("token_hash = ? AND (revoked_at = '' OR revoked_at IS NULL)", auth.HashToken(rawToken)).
		Update("revoked_at", now)
	return res.Error
}

func (s *Store) RevokeRefreshTokensForUser(account string) error {
	now := models.NowISO()
	return s.db.Model(&DBOAuthRefreshToken{}).
		Where("account = ? AND (revoked_at = '' OR revoked_at IS NULL)", account).
		Update("revoked_at", now).Error
}

// RotateRefreshToken 撤销旧 refresh 并写入新 token。
func (s *Store) RotateRefreshToken(oldRaw, newRaw, clientID, account string, scopes []string, epoch int64, ttl time.Duration) error {
	if err := s.RevokeRefreshToken(oldRaw); err != nil {
		return err
	}
	return s.SaveRefreshToken(newRaw, clientID, account, scopes, epoch, ttl)
}
