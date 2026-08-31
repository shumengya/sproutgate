package handlers

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"sproutgate-backend/internal/auth"
	"sproutgate-backend/internal/storage"
)

// ListAdminOAuthClients GET /api/admin/oauth-clients
func (h *Handler) ListAdminOAuthClients(c *gin.Context) {
	list, err := h.store.ListOAuthClients()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list clients"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"clients": list})
}

// CreateAdminOAuthClient POST /api/admin/oauth-clients
func (h *Handler) CreateAdminOAuthClient(c *gin.Context) {
	var req struct {
		ClientID     string   `json:"clientId"`
		Name         string   `json:"name"`
		RedirectURIs []string `json:"redirectUris"`
		Scopes       []string `json:"scopes"`
		IsPublic     bool     `json:"isPublic"`
		IsFirstParty bool     `json:"isFirstParty"`
		ClientSecret string   `json:"clientSecret"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	req.ClientID = strings.TrimSpace(req.ClientID)
	if req.ClientID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "clientId is required"})
		return
	}
	if len(req.RedirectURIs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "redirectUris is required"})
		return
	}
	secret := strings.TrimSpace(req.ClientSecret)
	if !req.IsPublic && secret == "" {
		s, err := auth.RandomURLToken(32)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate secret"})
			return
		}
		secret = s
	}
	created, err := h.store.CreateOAuthClient(storage.OAuthClient{
		ClientID:     req.ClientID,
		Name:         req.Name,
		RedirectURIs: req.RedirectURIs,
		Scopes:       req.Scopes,
		IsPublic:     req.IsPublic,
		IsFirstParty: req.IsFirstParty,
		Enabled:      true,
	}, secret)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	resp := gin.H{"client": created}
	if !created.IsPublic {
		resp["clientSecret"] = secret
	}
	c.JSON(http.StatusCreated, resp)
}

// UpdateAdminOAuthClient PUT /api/admin/oauth-clients/:clientId
func (h *Handler) UpdateAdminOAuthClient(c *gin.Context) {
	id := strings.TrimSpace(c.Param("clientId"))
	var req struct {
		Name         string   `json:"name"`
		RedirectURIs []string `json:"redirectUris"`
		Scopes       []string `json:"scopes"`
		IsPublic     *bool    `json:"isPublic"`
		Enabled      *bool    `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	existing, found, err := h.store.GetOAuthClient(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load client"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "client not found"})
		return
	}
	patch := existing
	if strings.TrimSpace(req.Name) != "" {
		patch.Name = strings.TrimSpace(req.Name)
	}
	if req.RedirectURIs != nil {
		patch.RedirectURIs = req.RedirectURIs
	}
	if req.Scopes != nil {
		patch.Scopes = req.Scopes
	}
	if req.Enabled != nil {
		patch.Enabled = *req.Enabled
	}
	if req.IsPublic != nil && !existing.IsFirstParty {
		patch.IsPublic = *req.IsPublic
	}
	updated, err := h.store.UpdateOAuthClient(id, patch)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusNotFound, gin.H{"error": "client not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"client": updated})
}

// DeleteAdminOAuthClient DELETE /api/admin/oauth-clients/:clientId
func (h *Handler) DeleteAdminOAuthClient(c *gin.Context) {
	id := strings.TrimSpace(c.Param("clientId"))
	if err := h.store.DeleteOAuthClient(id); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusNotFound, gin.H{"error": "client not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// RotateAdminOAuthClientSecret POST /api/admin/oauth-clients/:clientId/rotate-secret
func (h *Handler) RotateAdminOAuthClientSecret(c *gin.Context) {
	id := strings.TrimSpace(c.Param("clientId"))
	sec, err := h.store.RotateOAuthClientSecret(id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusNotFound, gin.H{"error": "client not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"clientId": id, "clientSecret": sec})
}
