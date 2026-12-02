package middleware

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
)

const (
	UserIDHeader = "X-User-Id"

	AccessCookieName = "access_token"
	accessExpiryKey  = "access_token_expiry"
)

var (
	errEmptyToken    = errors.New("empty token")
	errUserIDMissing = errors.New("user_id claim missing")
)

type accessClaims struct {
	jwt.RegisteredClaims
	UserID string `json:"user_id"`
}

func Auth(jwtSecret string) fiber.Handler {
	secret := []byte(jwtSecret)

	return func(c *fiber.Ctx) error {
		token := c.Cookies(AccessCookieName)
		userID, expiresAt, err := parseAccessToken(token, secret)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"code":    int(codes.Unauthenticated),
				"message": "unauthenticated",
				"details": []any{},
			})
		}

		c.Request().Header.Set(UserIDHeader, userID.String())
		c.Locals(accessExpiryKey, expiresAt)
		return c.Next()
	}
}

func AccessExpiresAt(c *fiber.Ctx) time.Time {
	expiresAt, _ := c.Locals(accessExpiryKey).(time.Time)
	return expiresAt
}

func parseAccessToken(token string, secret []byte) (uuid.UUID, time.Time, error) {
	if token == "" {
		return uuid.Nil, time.Time{}, errEmptyToken
	}

	claims := &accessClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return uuid.Nil, time.Time{}, err
	}

	if claims.UserID == "" {
		return uuid.Nil, time.Time{}, errUserIDMissing
	}

	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return uuid.Nil, time.Time{}, err
	}

	return userID, claims.ExpiresAt.Time, nil
}
