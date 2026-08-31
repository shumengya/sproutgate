//go:generate swag init -g main.go -o docs --parseInternal

// @title 萌芽账户认证中心 API
// @version 0.1.0
// @description 统一认证、用户资料、每日签到、公开用户主页与管理端等 JSON HTTP 接口。
// @host localhost:8080
// @BasePath /

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description JWT：Authorization 头填写「Bearer 」+ token（示例：Bearer eyJ...）。

// @securityDefinitions.apikey AdminToken
// @in header
// @name X-Admin-Token
// @description 管理端令牌；也可使用 Query `token` 或与部分客户端相同的 `Authorization` 头（见实现）。

// @schemes http https
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "sproutgate-backend/docs"
	"sproutgate-backend/internal/database"
	"sproutgate-backend/internal/handlers"
	"sproutgate-backend/internal/storage"
)

func apiIntroPayload() gin.H {
	return gin.H{
		"name":        "SproutGate API",
		"title":       "萌芽账户认证中心",
		"description": "统一认证、用户资料、每日签到、公开用户主页与管理端等 JSON HTTP 接口。",
		"version":     "0.1.0",
		"links": gin.H{
			"health": "GET /api/health",
			"docs":   "GET /swagger/index.html",
		},
		"routePrefixes": []string{
			"/oauth — OAuth2 Authorization Code + OIDC（login 会话、authorize、token、userinfo、revoke）",
			"/.well-known — openid-configuration、jwks.json",
			"/api/auth — 注册、邮箱验证、令牌校验、当前用户、资料、签到、辅助邮箱、社交登录；可选 X-Auth-Client 记录应用接入（密码登录 API 已下线）",
			"/api/public — 公开用户目录与资料、主页点赞、注册策略",
			"/api/admin — 用户 CRUD、签到与注册/邀请码、OAuth 客户端与出站 IdP 配置（请求头 X-Admin-Token 或 Query token）",
		},
	}
}

// GetRoot
// @Summary API 简介 JSON
// @Description 与 GET /api 相同，返回名称、版本与路由前缀说明。
// @Tags meta
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router / [get]
func GetRoot(c *gin.Context) {
	c.JSON(http.StatusOK, apiIntroPayload())
}

// GetAPI
// @Summary API 简介 JSON
// @Description 与 GET / 相同。
// @Tags meta
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api [get]
func GetAPI(c *gin.Context) {
	c.JSON(http.StatusOK, apiIntroPayload())
}

// GetHealth
// @Summary 健康检查
// @Tags meta
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/health [get]
func GetHealth(c *gin.Context) {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"env":    env,
	})
}

func main() {
	db, err := database.Open()
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}

	store, err := storage.NewStore(db)
	if err != nil {
		log.Fatalf("初始化储存失败: %v", err)
	}

	router := gin.Default()
	router.Use(cors.New(cors.Config{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Type", "Authorization", "X-Admin-Token", "X-Visit-Ip", "X-Visit-Location", "X-Auth-Client", "X-Auth-Client-Name"},
		MaxAge:       12 * time.Hour,
	}))

	handler := handlers.NewHandler(store)

	router.GET("/", GetRoot)
	router.GET("/api", GetAPI)

	router.GET("/api/health", GetHealth)

	router.GET("/api/docs", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/swagger/index.html")
	})
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// OIDC Discovery & JWKS
	router.GET("/.well-known/openid-configuration", handler.OIDCDiscovery)
	router.GET("/.well-known/jwks.json", handler.OIDCJWKS)

	// OAuth2 Authorization Server + OIDC
	router.POST("/oauth/login", handler.OAuthLogin)
	router.GET("/oauth/authorize", handler.OAuthAuthorizeGET)
	router.POST("/oauth/authorize", handler.OAuthAuthorizePOST)
	router.POST("/oauth/token", handler.OAuthToken)
	router.POST("/oauth/revoke", handler.OAuthRevoke)
	router.GET("/oauth/userinfo", handler.OAuthUserInfo)
	// aliases under /api/oauth
	router.POST("/api/oauth/login", handler.OAuthLogin)
	router.GET("/api/oauth/authorize", handler.OAuthAuthorizeGET)
	router.POST("/api/oauth/authorize", handler.OAuthAuthorizePOST)
	router.POST("/api/oauth/token", handler.OAuthToken)
	router.POST("/api/oauth/revoke", handler.OAuthRevoke)
	router.GET("/api/oauth/userinfo", handler.OAuthUserInfo)

	// POST /api/auth/login 已下线：请使用 OAuth2 Authorization Code（/oauth/login 仅建会话）
	router.POST("/api/auth/register", handler.Register)
	router.POST("/api/auth/verify-email", handler.VerifyEmail)
	router.POST("/api/auth/forgot-password", handler.ForgotPassword)
	router.POST("/api/auth/reset-password", handler.ResetPassword)
	router.POST("/api/auth/secondary-email/request", handler.RequestSecondaryEmail)
	router.POST("/api/auth/secondary-email/verify", handler.VerifySecondaryEmail)
	router.POST("/api/auth/verify", handler.Verify)
	router.GET("/api/auth/me", handler.Me)
	router.POST("/api/auth/check-in", handler.CheckIn)
	router.PUT("/api/auth/profile", handler.UpdateProfile)
	// 扫码登录：已登录用户生成码 → 其他设备扫码兑换 session
	router.POST("/api/auth/qr-login/create", handler.QRLoginCreate)
	router.GET("/api/auth/qr-login/status", handler.QRLoginStatus)
	router.GET("/api/auth/qr-login/preview", handler.QRLoginPreview)
	router.POST("/api/auth/qr-login/claim", handler.QRLoginClaim)
	router.POST("/api/auth/qr-login/revoke", handler.QRLoginRevoke)
	router.GET("/api/auth/qr-login/qr.png", handler.QRLoginQRImage)
	router.GET("/api/auth/oauth/:provider/start", handler.OAuthStart)
	router.GET("/api/auth/oauth/:provider/callback", handler.OAuthCallback)
	router.POST("/api/auth/oauth/:provider/bind", handler.OAuthBindURL)
	router.DELETE("/api/auth/oauth/:provider", handler.OAuthUnlink)
	router.GET("/api/public/users", handler.ListPublicUsers)
	router.GET("/api/public/users/:account", handler.GetPublicUser)
	router.POST("/api/public/users/:account/like", handler.PostPublicProfileLike)
	router.GET("/api/public/registration-policy", handler.GetPublicRegistrationPolicy)

	admin := router.Group("/api/admin")
	admin.Use(handler.AdminMiddleware())
	admin.GET("/users", handler.ListUsers)
	admin.POST("/users", handler.CreateUser)
	admin.PUT("/users/:account", handler.UpdateUser)
	admin.DELETE("/users/:account", handler.DeleteUser)
	admin.GET("/check-in/config", handler.GetCheckInConfig)
	admin.PUT("/check-in/config", handler.UpdateCheckInConfig)
	admin.GET("/registration", handler.GetAdminRegistration)
	admin.PUT("/registration", handler.PutAdminRegistrationPolicy)
	admin.POST("/registration/invites", handler.PostAdminInvite)
	admin.DELETE("/registration/invites/:code", handler.DeleteAdminInvite)
	admin.GET("/oauth", handler.GetAdminOAuth)
	admin.PUT("/oauth", handler.PutAdminOAuth)
	admin.GET("/oauth-clients", handler.ListAdminOAuthClients)
	admin.POST("/oauth-clients", handler.CreateAdminOAuthClient)
	admin.PUT("/oauth-clients/:clientId", handler.UpdateAdminOAuthClient)
	admin.DELETE("/oauth-clients/:clientId", handler.DeleteAdminOAuthClient)
	admin.POST("/oauth-clients/:clientId/rotate-secret", handler.RotateAdminOAuthClientSecret)
	admin.GET("/turnstile", handler.GetAdminTurnstile)
	admin.PUT("/turnstile", handler.PutAdminTurnstile)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
