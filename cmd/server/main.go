package main

import (
"context"
"fmt"
"log"

"github.com/gin-gonic/gin"
"github.com/joho/godotenv"
"github.com/redis/go-redis/v9"

"keycloak-auth-backend/internal/config"
"keycloak-auth-backend/internal/handler"
"keycloak-auth-backend/internal/middleware"
"keycloak-auth-backend/internal/service"
"keycloak-auth-backend/pkg/logger"
)

func init() {
if err := godotenv.Load(); err != nil {
log.Println("No .env file found, using environment variables")
}
}

func main() {
// Load configuration
cfg := config.Load()

// Set logging level
logger.SetLevel(cfg.LogLevel)
logger.Info("Starting authentication service")

// Initialize Redis
redisClient := redis.NewClient(&redis.Options{
Addr:     cfg.RedisAddr,
Password: cfg.RedisPassword,
DB:       cfg.RedisDB,
})
defer redisClient.Close()

// Test Redis connection
ctx := context.Background()
if err := redisClient.Ping(ctx).Err(); err != nil {
logger.Fatal("Failed to connect to Redis: %v", err)
}
logger.Info("✓ Connected to Redis")

// Initialize auth service
authSvc, err := service.NewAuthService(cfg, redisClient)
if err != nil {
logger.Fatal("Failed to initialize auth service: %v", err)
}
logger.Info("✓ Auth service initialized with OIDC provider")

// Initialize handlers
authHandler := handler.NewAuthHandler(authSvc)

// Setup Gin router
if cfg.Environment == "production" {
gin.SetMode(gin.ReleaseMode)
}

router := gin.New()

// Middleware (order matters)
router.Use(middleware.RequestID())
router.Use(middleware.Logger())
router.Use(middleware.SecurityHeaders())
router.Use(middleware.CORS(cfg.AllowedOrigins))
router.Use(gin.Recovery())

// Public auth routes (no authentication required)
authRoutes := router.Group("/auth")
{
authRoutes.POST("/signup", authHandler.Signup)
authRoutes.POST("/login", authHandler.Login)
authRoutes.GET("/callback", authHandler.Callback)
authRoutes.POST("/forgot-password", authHandler.ForgotPassword)
authRoutes.POST("/reset-password", authHandler.ResetPassword)
authRoutes.GET("/sso/:provider", authHandler.SSO)
authRoutes.GET("/health", authHandler.Health)
}

// Protected auth routes (require authentication)
protectedRoutes := router.Group("")
protectedRoutes.Use(middleware.AuthRequired(authSvc))
{
protectedRoutes.GET("/auth/me", authHandler.GetMe)
protectedRoutes.POST("/auth/logout", authHandler.Logout)
protectedRoutes.POST("/auth/logout-all", authHandler.LogoutAll)
protectedRoutes.POST("/auth/refresh", authHandler.Refresh)
}

// Admin routes (require admin role)
adminRoutes := router.Group("")
adminRoutes.Use(middleware.AuthRequired(authSvc))
adminRoutes.Use(middleware.RequireRole("admin"))
{
// Admin endpoints would go here
adminRoutes.GET("/admin/users", func(c *gin.Context) {
c.JSON(200, gin.H{"message": "List users endpoint"})
})
}

// 404 handler
router.NoRoute(func(c *gin.Context) {
c.JSON(404, gin.H{
"code":    "NOT_FOUND",
"message": "Endpoint not found",
})
})

// Start server
addr := fmt.Sprintf("%s:%d", cfg.ServerHost, cfg.ServerPort)
logger.Info("Server listening on %s", addr)

if err := router.Run(addr); err != nil {
logger.Fatal("Server failed: %v", err)
}
}
