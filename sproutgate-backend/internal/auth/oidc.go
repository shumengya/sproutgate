package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// OIDCKeyMaterial 持久化到 app_configs 的 RSA 密钥。
type OIDCKeyMaterial struct {
	KeyID      string `json:"kid"`
	PrivatePEM string `json:"privatePem"`
	PublicPEM  string `json:"publicPem"`
}

// IDTokenInput OIDC id_token 参数。
type IDTokenInput struct {
	Subject           string
	Audience          string
	Nonce             string
	AuthTime          time.Time
	Name              string
	PreferredUsername string
	Picture           string
	Email             string
	EmailVerified     bool
	IncludeProfile    bool
	IncludeEmail      bool
	AccessToken       string // 用于 at_hash
	TTL               time.Duration
}

// GenerateRSAKey 生成 2048-bit RSA 并序列化为 PEM。
func GenerateRSAKey() (*OIDCKeyMaterial, *rsa.PrivateKey, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	privDER := x509.MarshalPKCS1PrivateKey(key)
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privDER})
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	kidBytes := make([]byte, 8)
	if _, err := rand.Read(kidBytes); err != nil {
		return nil, nil, err
	}
	mat := &OIDCKeyMaterial{
		KeyID:      base64.RawURLEncoding.EncodeToString(kidBytes),
		PrivatePEM: string(privPEM),
		PublicPEM:  string(pubPEM),
	}
	return mat, key, nil
}

// ParseRSAPrivateKey 从 PEM 解析私钥。
func ParseRSAPrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, errors.New("invalid private pem")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not rsa private key")
	}
	return key, nil
}

// PublicKeyFromPrivate 取公钥。
func PublicKeyFromPrivate(priv *rsa.PrivateKey) *rsa.PublicKey {
	if priv == nil {
		return nil
	}
	return &priv.PublicKey
}

// JWKS 返回 RFC 7517 JWK Set（仅公钥）。
func JWKS(kid string, pub *rsa.PublicKey) (map[string]any, error) {
	if pub == nil {
		return nil, errors.New("public key required")
	}
	n := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())
	jwk := map[string]any{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": kid,
		"n":   n,
		"e":   e,
	}
	return map[string]any{"keys": []any{jwk}}, nil
}

// idTokenClaims OIDC id_token。
type idTokenClaims struct {
	Nonce             string `json:"nonce,omitempty"`
	AuthTime          int64  `json:"auth_time,omitempty"`
	AtHash            string `json:"at_hash,omitempty"`
	Name              string `json:"name,omitempty"`
	PreferredUsername string `json:"preferred_username,omitempty"`
	Picture           string `json:"picture,omitempty"`
	Email             string `json:"email,omitempty"`
	EmailVerified     *bool  `json:"email_verified,omitempty"`
	jwt.RegisteredClaims
}

// SignIDToken 签发 OIDC id_token（RS256）。
func (s *Signer) SignIDToken(in IDTokenInput) (string, error) {
	if s == nil || s.PrivateKey == nil {
		return "", errors.New("signer not configured")
	}
	if strings.TrimSpace(in.Subject) == "" || strings.TrimSpace(in.Audience) == "" {
		return "", errors.New("sub and aud required")
	}
	ttl := in.TTL
	if ttl <= 0 {
		ttl = time.Hour
	}
	now := time.Now()
	authTime := in.AuthTime
	if authTime.IsZero() {
		authTime = now
	}
	claims := idTokenClaims{
		Nonce:    strings.TrimSpace(in.Nonce),
		AuthTime: authTime.Unix(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer,
			Subject:   in.Subject,
			Audience:  jwt.ClaimStrings{in.Audience},
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	if in.IncludeProfile {
		claims.Name = in.Name
		claims.PreferredUsername = in.PreferredUsername
		claims.Picture = in.Picture
	}
	if in.IncludeEmail {
		claims.Email = in.Email
		v := in.EmailVerified
		claims.EmailVerified = &v
	}
	if at := strings.TrimSpace(in.AccessToken); at != "" {
		claims.AtHash = atHashRS256(at)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	if s.KeyID != "" {
		token.Header["kid"] = s.KeyID
	}
	return token.SignedString(s.PrivateKey)
}

// atHashRS256 OIDC at_hash：access_token 的 SHA-256 左半 base64url。
func atHashRS256(accessToken string) string {
	sum := sha256.Sum256([]byte(accessToken))
	half := sum[:len(sum)/2]
	return base64.RawURLEncoding.EncodeToString(half)
}

// MarshalOIDCConfig 便于调试。
func MarshalOIDCConfig(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
