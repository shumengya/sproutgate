package handlers

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"sproutgate-backend/internal/clientgeo"
	"sproutgate-backend/internal/models"
)

// Verify
// @Summary 校验 access token（JWT）
// @Description 校验 OAuth2 access_token 是否有效；可在请求头带 X-Auth-Client / X-Auth-Client-Name 记录接入应用。session token 无效。
// @Tags auth
// @Accept json
// @Produce json
// @Param body body VerifyRequest true "token"
// @Success 200 {object} map[string]interface{} "valid、user"
// @Failure 400 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /api/auth/verify [post]
func (h *Handler) Verify(c *gin.Context) {
	var req VerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "token is required"})
		return
	}
	claims, err := h.parseAccessClaims(req.Token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"valid": false, "error": "invalid token"})
		return
	}
	user, found, err := h.store.GetUser(claims.Account)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user"})
		return
	}
	if !found {
		c.JSON(http.StatusUnauthorized, gin.H{"valid": false, "error": "user not found"})
		return
	}
	if user.Banned {
		writeBanJSON(c, user.BanReason)
		return
	}
	if abortIfTokenEpochStale(c, claims, user) {
		return
	}
	if cid, cname, ok := authClientFromHeaders(c); ok {
		_, _ = h.store.RecordAuthClient(claims.Account, cid, cname)
	}
	c.JSON(http.StatusOK, gin.H{"valid": true, "user": user.Public()})
}

// Me
// @Summary 当前用户（含签到摘要）
// @Description 需要 Authorization: Bearer。可选头：X-Visit-Ip、X-Visit-Location、X-Auth-Client、X-Auth-Client-Name。
// @Tags auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param X-Visit-Ip header string false "访客 IP"
// @Param X-Visit-Location header string false "访客地区展示文案"
// @Param X-Auth-Client header string false "接入应用 ID"
// @Param X-Auth-Client-Name header string false "接入应用名称"
// @Success 200 {object} map[string]interface{} "user、checkIn"
// @Failure 401 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /api/auth/me [get]
func (h *Handler) Me(c *gin.Context) {
	token := bearerToken(c.GetHeader("Authorization"))
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
		return
	}
	claims, err := h.parseAccessClaims(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}
	user, found, err := h.store.GetUser(claims.Account)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user"})
		return
	}
	if !found {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if abortIfUserBanned(c, user) {
		return
	}
	if abortIfTokenEpochStale(c, claims, user) {
		return
	}
	if cid, cname, ok := authClientFromHeaders(c); ok {
		if rec, err := h.store.RecordAuthClient(claims.Account, cid, cname); err == nil {
			user = rec
		}
	}
	today := models.CurrentActivityDate()
	nowAt := models.CurrentActivityTime()
	user, _, err = h.store.RecordVisit(claims.Account, today, nowAt)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save visit"})
		return
	}
	visitIP := strings.TrimSpace(c.GetHeader("X-Visit-Ip"))
	visitLoc := strings.TrimSpace(c.GetHeader("X-Visit-Location"))
	if visitIP == "" {
		visitIP = strings.TrimSpace(c.ClientIP())
	}
	lookupURL := strings.TrimSpace(os.Getenv("GEO_LOOKUP_URL"))
	if lookupURL == "" {
		lookupURL = clientgeo.DefaultLookupURL
	}
	if visitLoc == "" && visitIP != "" {
		if loc, geoErr := clientgeo.FetchDisplayLocation(c.Request.Context(), lookupURL, visitIP); geoErr == nil {
			visitLoc = loc
		}
	}
	if visitIP != "" || visitLoc != "" {
		user, err = h.store.UpdateLastVisitMeta(claims.Account, visitIP, visitLoc)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save visit meta"})
			return
		}
	}
	checkInConfig := h.store.CheckInConfig()
	c.JSON(http.StatusOK, gin.H{
		"user": user.OwnerPublic(),
		"checkIn": gin.H{
			"rewardCoins":     checkInConfig.RewardCoins,
			"checkedInToday":  user.LastCheckInDate == today,
			"lastCheckInDate": user.LastCheckInDate,
			"lastCheckInAt":   user.LastCheckInAt,
			"today":           today,
		},
	})
}
