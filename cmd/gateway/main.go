package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Game-WW/gateway-be/docs"
	gamespb "github.com/Game-WW/gateway-be/gen/games"
	"github.com/Game-WW/gateway-be/internal/client"
	"github.com/Game-WW/gateway-be/internal/config"
	"github.com/Game-WW/gateway-be/internal/middleware"
	"github.com/Game-WW/gateway-be/internal/proxy"
	"github.com/Game-WW/gateway-be/internal/socket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("config: .env not found, using defaults")
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("fatal: %v", err)
	}

	usersConn, err := client.NewUsersConn(cfg.UsersGRPCAddr)
	if err != nil {
		log.Fatalf("fatal: %v", err)
	}
	defer usersConn.Close()

	gamesConn, err := client.NewGamesConn(cfg.GamesGRPCAddr)
	if err != nil {
		log.Fatalf("fatal: %v", err)
	}
	defer gamesConn.Close()

	mux, err := proxy.NewMux(context.Background(), usersConn, cfg.CookieSecure)
	if err != nil {
		log.Fatalf("fatal: %v", err)
	}

	app := fiber.New(fiber.Config{
		AppName:      "gateway",
		BodyLimit:    8 << 20,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.AllowedOrigins,
		AllowHeaders:     "Authorization, Content-Type, X-Auth-Code, X-Code-Verifier",
		AllowCredentials: true,
	}))

	docs.Register(app)
	socket.Register(ctx, app, cfg.AllowedOrigins, gamespb.NewGamesServiceClient(gamesConn), cfg.JWTSecret)

	proxyHandler := adaptor.HTTPHandler(mux)

	api := app.Group("/api/v1")
	api.Post("/auth/login/:provider", middleware.HeadersWithAuthorization(), proxyHandler)
	api.Post("/identities/:provider", middleware.HeadersWithAuthorization(), middleware.Auth(cfg.JWTSecret), proxyHandler)
	api.Post("/auth/refresh", middleware.Headers(), middleware.RefreshToken(), proxyHandler)
	api.Post("/auth/logout", middleware.Headers(), middleware.RefreshToken(), proxyHandler)
	api.All("/auth/*", middleware.Headers(), proxyHandler)
	api.All("/*", middleware.Headers(), middleware.Auth(cfg.JWTSecret), proxyHandler)

	addr := ":" + strconv.Itoa(cfg.Port)
	go func() {
		if err := app.Listen(addr); err != nil {
			log.Fatalf("server: failed to listen on %s: %v", addr, err)
		}
	}()

	<-ctx.Done()
	log.Println("server: shutting down")

	if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
		log.Printf("server: shutdown: %v", err)
	}
}
