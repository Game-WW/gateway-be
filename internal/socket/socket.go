package socket

import (
	"context"
	"strings"
	"sync"
	"time"

	gamespb "github.com/Game-WW/gateway-be/gen/games"
	"github.com/Game-WW/gateway-be/internal/middleware"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"google.golang.org/grpc/metadata"
)

const (
	socketRoute           = "/api/v1/ws"
	socketUserIDKey       = "socket_user_id"
	socketExpiresAtKey    = "socket_expires_at"
	socketReservationKey  = "socket_reservation"
	userIDMetadataKey     = "x-user-id"
	handshakeTimeout      = 10 * time.Second
	unknownCommandMessage = "unknown command"
)

type gameHandler struct {
	allowStream    func() bool
	conn           *connection
	client         gamespb.GamesServiceClient
	cancelSearchFn context.CancelFunc
	searchDone     <-chan struct{}
	searchMu       sync.Mutex
	searchID       string
	searchVersion  uint64
	searchFinished bool
	confirming     bool
	cancelConfirm  context.CancelFunc
	sessionMu      sync.Mutex
	sessionVersion uint64
	sessionClosed  bool
	cancelSession  context.CancelFunc
	session        gamespb.GamesService_StreamSessionClient
	sessionGameID  string
	sessionState   event
}

func Register(ctx context.Context, app *fiber.App, allowedOrigins string, client gamespb.GamesServiceClient, secret string) {
	origins := strings.Split(allowedOrigins, ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	origins = append(origins, "")

	limits := &socketLimits{users: make(map[string]*socketUsage)}
	upgrade := websocket.New(func(ws *websocket.Conn) {
		userID, _ := ws.Locals(socketUserIDKey).(string)
		expiresAt, _ := ws.Locals(socketExpiresAtKey).(time.Time)
		reservation := ws.Locals(socketReservationKey).(*time.Timer)
		if !reservation.Stop() {
			ws.Close()
			return
		}
		defer limits.release(userID)
		ctx, cancel := context.WithDeadlineCause(ctx, expiresAt, errAccessTokenExpired)
		defer cancel()
		ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs(userIDMetadataKey, userID))
		conn := newConnection(ctx, ws)
		defer conn.close()

		handler := gameHandler{
			conn:        conn,
			client:      client,
			allowStream: func() bool { return limits.allowStream(userID) },
		}
		handler.serve()
	}, websocket.Config{Origins: origins, HandshakeTimeout: handshakeTimeout})

	app.Get(socketRoute, middleware.Auth(secret), func(c *fiber.Ctx) error {
		userID := c.Get(middleware.UserIDHeader)
		expiresAt := middleware.AccessExpiresAt(c)
		if userID == "" || expiresAt.IsZero() || !expiresAt.After(time.Now()) {
			return fiber.ErrUnauthorized
		}
		userID = strings.Clone(userID)
		if !limits.acquire(userID) {
			return fiber.ErrTooManyRequests
		}
		c.Locals(socketUserIDKey, userID)
		c.Locals(socketExpiresAtKey, expiresAt)
		reservation := time.AfterFunc(handshakeTimeout, func() { limits.release(userID) })
		c.Locals(socketReservationKey, reservation)
		if err := upgrade(c); err != nil {
			if reservation.Stop() {
				limits.release(userID)
			}
			return err
		}
		return nil
	})
}

func (s *gameHandler) serve() {
	for {
		cmd, err := s.conn.read()
		if err != nil {
			return
		}

		switch {
		case cmd.Channel != channelGame:
			s.send(event{Type: eventTypeError, Code: errorCodeUnknownCommand, Message: unknownCommandMessage})
		case cmd.Type == commandTypeStartSearch:
			s.startSearch(cmd.TimeControl)
		case cmd.Type == commandTypeConfirmMatch:
			s.confirmMatch(cmd.SearchID)
		case cmd.Type == commandTypeCancelSearch:
			s.cancelSearch()
		case cmd.Type == commandTypeJoinSession:
			s.joinSession(cmd.GameID)
		case cmd.Type == commandTypePlayMove:
			s.playMove(cmd.GameID, cmd.CommandID, cmd.UCI, cmd.ExpectedPly)
		case cmd.Type == commandTypeResign:
			s.resign(cmd.GameID, cmd.CommandID)
		case cmd.Type == commandTypeOfferDraw:
			s.offerDraw(cmd.GameID, cmd.CommandID)
		case cmd.Type == commandTypeRespondDraw:
			s.respondDraw(cmd.GameID, cmd.CommandID, cmd.Accept)
		default:
			s.send(event{Type: eventTypeError, Code: errorCodeUnknownCommand, Message: unknownCommandMessage})
		}
	}
}

func (s *gameHandler) send(e event) error {
	if e.Clock != nil {
		clock := *e.Clock
		clock.ServerTimeMS = time.Now().UnixMilli()
		e.Clock = &clock
	}
	e.Channel = channelGame
	return s.conn.send(e)
}
