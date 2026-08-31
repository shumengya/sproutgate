package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"sproutgate-backend/internal/auth"
)

// OIDCDiscovery GET /.well-known/openid-configuration
func (h *Handler) OIDCDiscovery(c *gin.Context) {
	issuer := publicIssuerBase(c)
	if issuer == "" {
		oauthError(c, http.StatusInternalServerError, "server_error", "cannot resolve issuer; set PUBLIC_API_BASE")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"issuer":                                issuer,
		"authorization_endpoint":                issuer + "/oauth/authorize",
		"token_endpoint":                        issuer + "/oauth/token",
		"userinfo_endpoint":                     issuer + "/oauth/userinfo",
		"revocation_endpoint":                   issuer + "/oauth/revoke",
		"jwks_uri":                              issuer + "/.well-known/jwks.json",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post", "none"},
		"scopes_supported":                      []string{"openid", "profile", "email", "offline_access"},
		"claims_supported": []string{
			"sub", "iss", "aud", "exp", "iat", "auth_time", "nonce", "at_hash",
			"name", "preferred_username", "picture", "email", "email_verified",
		},
		"code_challenge_methods_supported": []string{"S256"},
		"request_parameter_supported":      false,
		"request_uri_parameter_supported":  false,
	})
}

// OIDCJWKS GET /.well-known/jwks.json
func (h *Handler) OIDCJWKS(c *gin.Context) {
	pub := h.store.RSAPublicKey()
	if pub == nil {
		oauthError(c, http.StatusInternalServerError, "server_error", "signing keys unavailable")
		return
	}
	set, err := auth.JWKS(h.store.OIDCKeyID(), pub)
	if err != nil {
		oauthError(c, http.StatusInternalServerError, "server_error", err.Error())
		return
	}
	c.JSON(http.StatusOK, set)
}
