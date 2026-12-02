package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"
)

const (
	UserAgentHeader     = "X-User-Agent"
	RefreshTokenHeader  = "X-Refresh-Token"
	ClientIPHeader      = "X-Forwarded-For"
	AuthorizationHeader = "Authorization"

	RefreshCookieName = "refresh_token"
)

// Headers готовит заголовки, которые proxy переложит в gRPC metadata.
func Headers() fiber.Handler {
	return headers(false)
}

func HeadersWithAuthorization() fiber.Handler {
	return headers(true)
}

func headers(keepAuthorization bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		h := &c.Request().Header

		h.Del(UserIDHeader)
		h.Del(ClientIPHeader)
		h.Del(RefreshTokenHeader)
		if !keepAuthorization {
			h.Del(AuthorizationHeader)
		}

		setOrDel(h, ClientIPHeader, c.IP())
		setOrDel(h, UserAgentHeader, c.Get(fiber.HeaderUserAgent))

		return c.Next()
	}
}

func RefreshToken() fiber.Handler {
	return func(c *fiber.Ctx) error {
		setOrDel(&c.Request().Header, RefreshTokenHeader, c.Cookies(RefreshCookieName))
		return c.Next()
	}
}

func setOrDel(h *fasthttp.RequestHeader, key, value string) {
	if value == "" {
		h.Del(key)
		return
	}
	h.Set(key, value)
}
