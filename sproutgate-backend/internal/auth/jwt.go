package auth

import (
	"crypto/rsa"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	TokenUseAccess  = "access"
	TokenUseSession = "session"
)

// Claims 统一 JWT 载荷。旧版仅含 account/epoch；新版含 token_use/scope/client_id。
type Claims struct {
	Account    string `json:"account"`
	TokenEpoch int64  `json:"epoch"` // 与 users.token_epoch 一致；封禁等会递增
	TokenUse   string `json:"token_use,omitempty"`
	ClientID   string `json:"client_id,omitempty"`
	Scope      string `json:"scope,omitempty"`
	jwt.RegisteredClaims
}

// IsAccessToken 资源接口只接受 access（或旧版无 token_use 的 JWT）。
func (c *Claims) IsAccessToken() bool {
	if c == nil {
		return false
	}
	u := strings.TrimSpace(c.TokenUse)
	return u == "" || u == TokenUseAccess
}

// IsSessionToken 授权会话令牌，不可调用业务资源 API。
func (c *Claims) IsSessionToken() bool {
	return c != nil && strings.TrimSpace(c.TokenUse) == TokenUseSession
}

// TokenInput 签发参数。
type TokenInput struct {
	Account    string
	TokenEpoch int64
	TokenUse   string
	ClientID   string
	Scope      string
	Audience   []string
	TTL        time.Duration
}

// Signer 用 RSA 私钥签发 JWT（access / session / 可复用）。
type Signer struct {
	PrivateKey *rsa.PrivateKey
	KeyID      string
	Issuer     string
}

func (s *Signer) Generate(in TokenInput) (string, time.Time, error) {
	if s == nil || s.PrivateKey == nil {
		return "", time.Time{}, errors.New("signer not configured")
	}
	if strings.TrimSpace(in.Account) == "" {
		return "", time.Time{}, errors.New("account is required")
	}
	if in.TTL <= 0 {
		in.TTL = 7 * 24 * time.Hour
	}
	now := time.Now()
	expiresAt := now.Add(in.TTL)
	use := strings.TrimSpace(in.TokenUse)
	if use == "" {
		use = TokenUseAccess
	}
	claims := Claims{
		Account:    in.Account,
		TokenEpoch: in.TokenEpoch,
		TokenUse:   use,
		ClientID:   strings.TrimSpace(in.ClientID),
		Scope:      strings.TrimSpace(in.Scope),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer,
			Subject:   in.Account,
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			Audience:  in.Audience,
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	if s.KeyID != "" {
		token.Header["kid"] = s.KeyID
	}
	signed, err := token.SignedString(s.PrivateKey)
	return signed, expiresAt, err
}

// GenerateToken 兼容旧调用：HS256 access token（过渡；新代码请用 Signer）。
func GenerateToken(secret []byte, issuer string, account string, tokenEpoch int64, ttl time.Duration) (string, time.Time, error) {
	if account == "" {
		return "", time.Time{}, errors.New("account is required")
	}
	expiresAt := time.Now().Add(ttl)
	claims := Claims{
		Account:    account,
		TokenEpoch: tokenEpoch,
		TokenUse:   TokenUseAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   account,
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(secret)
	return signed, expiresAt, err
}

// ParseToken 兼容旧 HS256；优先尝试由 ParseFlexible 处理。
func ParseToken(secret []byte, issuer string, tokenString string) (*Claims, error) {
	return ParseFlexible(secret, nil, issuer, tokenString)
}

// ParseFlexible 同时支持 RS256（当前）与 HS256（遗留）。
func ParseFlexible(hsSecret []byte, rsaPub *rsa.PublicKey, issuer string, tokenString string) (*Claims, error) {
	if tokenString == "" {
		return nil, errors.New("token is required")
	}
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (any, error) {
		switch token.Method.(type) {
		case *jwt.SigningMethodRSA:
			if rsaPub == nil {
				return nil, errors.New("rsa public key not configured")
			}
			return rsaPub, nil
		case *jwt.SigningMethodHMAC:
			if len(hsSecret) == 0 {
				return nil, errors.New("hmac secret not configured")
			}
			return hsSecret, nil
		default:
			return nil, errors.New("unexpected signing method")
		}
	}, jwt.WithIssuer(issuer))
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	if claims.Account == "" && claims.Subject != "" {
		claims.Account = claims.Subject
	}
	return claims, nil
}

// RequireAccess 解析并确保为 access token。
func RequireAccess(hsSecret []byte, rsaPub *rsa.PublicKey, issuer, tokenString string) (*Claims, error) {
	claims, err := ParseFlexible(hsSecret, rsaPub, issuer, tokenString)
	if err != nil {
		return nil, err
	}
	if !claims.IsAccessToken() {
		return nil, errors.New("session token not allowed")
	}
	return claims, nil
}

// RequireSession 解析并确保为 session token。
func RequireSession(hsSecret []byte, rsaPub *rsa.PublicKey, issuer, tokenString string) (*Claims, error) {
	claims, err := ParseFlexible(hsSecret, rsaPub, issuer, tokenString)
	if err != nil {
		return nil, err
	}
	if !claims.IsSessionToken() {
		return nil, errors.New("access token not allowed for this endpoint")
	}
	return claims, nil
}
