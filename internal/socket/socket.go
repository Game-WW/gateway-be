package socket

import (
	"context"
	"io"
	"strings"
	"sync"
	"time"

	gamespb "github.com/Game-WW/gateway-be/gen/games"
	"github.com/Game-WW/gateway-be/internal/middleware"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type command struct {
	SearchID    string               `json:"search_id"`
	Type        commandType          `json:"type"`
	TimeControl *gamespb.TimeControl `json:"time_control"`
}
type event struct {
	SearchID   string    `json:"search_id,omitempty"`
	ReadyCount uint32    `json:"ready_count,omitempty"`
	Type       eventType `json:"type"`
	GameID     string    `json:"game_id,omitempty"`
	Color      color     `json:"color,omitempty"`
	Code       errorCode `json:"code,omitempty"`
	OpponentID string    `json:"opponent_id,omitempty"`
	Message    string    `json:"message,omitempty"`
}

func Register(app *fiber.App, allowedOrigins string, client gamespb.GamesServiceClient, secret string) {
	origins := strings.Split(allowedOrigins, ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	origins = append(origins, "")
	app.Get("/api/v1/ws", middleware.Auth(secret), func(c *fiber.Ctx) error {
		c.Locals("socket_user_id", c.Get(middleware.UserIDHeader))
		return c.Next()
	}, websocket.New(func(conn *websocket.Conn) {
		defer conn.Close()
		userID, _ := conn.Locals("socket_user_id").(string)
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		var workers sync.WaitGroup
		defer func() {
			stop()
			conn.Close()
			workers.Wait()
		}()
		conn.SetReadLimit(4096)
		conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		conn.SetPongHandler(func(string) error {
			return conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		})
		var writeMu sync.Mutex
		send := func(e event) error {
			writeMu.Lock()
			defer writeMu.Unlock()
			conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			err := conn.WriteJSON(e)
			if err != nil {
				stop()
				conn.Close()
			}
			return err
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			ticker := time.NewTicker(25 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
						conn.Close()
						return
					}
				}
			}
		}()
		var cancelSearch context.CancelFunc
		defer func() {
			if cancelSearch != nil {
				cancelSearch()
			}
		}()
		for {
			var cmd command
			if conn.ReadJSON(&cmd) != nil {
				return
			}
			switch cmd.Type {
			case commandTypeStartSearch:
				if cancelSearch != nil {
					send(event{Type: eventTypeError, Code: errorCodeSearchAlreadyActive, Message: "search already started"})
					continue
				}
				if cmd.TimeControl == nil || cmd.TimeControl.GetMinutes() == 0 {
					send(event{Type: eventTypeError, Code: errorCodeInvalidTimeControl, Message: "time_control.minutes must be greater than zero"})
					continue
				}
				searchCtx, cancel := context.WithCancel(metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", userID)))
				cancelSearch = cancel
				workers.Add(1)
				go func() {
					defer workers.Done()
					stream, err := client.SearchGame(searchCtx, &gamespb.SearchGameRequest{TimeControl: cmd.TimeControl})
					if err != nil {
						if searchCtx.Err() == nil {
							send(errorEvent(err))
						}
						return
					}
					for {
						reply, err := stream.Recv()
						if err != nil {
							if err != io.EOF && searchCtx.Err() == nil {
								send(errorEvent(err))
							}
							return
						}
						e := event{Type: searchEventType(reply), SearchID: reply.GetSearchId(), ReadyCount: reply.GetReadyCount()}
						if g := reply.GetGame(); g != nil {
							e.GameID = g.GetId()
							e.Color = colorWhite
							e.OpponentID = g.GetBlackUserId()
							if g.GetBlackUserId() == userID {
								e.Color = colorBlack
								e.OpponentID = g.GetWhiteUserId()
							}
						}
						if send(e) != nil {
							return
						}
					}
				}()
			case commandTypeConfirmMatch:
				confirmCtx, cancel := context.WithTimeout(metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", userID)), 10*time.Second)
				_, err := client.ConfirmSearch(confirmCtx, &gamespb.ConfirmSearchRequest{SearchId: cmd.SearchID})
				cancel()
				if err != nil {
					send(errorEvent(err))
				}
			case commandTypeCancelSearch:
				if cancelSearch != nil {
					cancelSearch()
				}
				send(event{Type: eventTypeSearchCancelled})
				return
			default:
				send(event{Type: eventTypeError, Code: errorCodeUnknownCommand, Message: "unknown command"})
			}
		}
	}, websocket.Config{Origins: origins, HandshakeTimeout: 10 * time.Second}))
}

func errorEvent(err error) event {
	code := errorCodeInternal
	switch status.Code(err) {
	case codes.InvalidArgument:
		code = errorCodeInvalidTimeControl
	case codes.AlreadyExists:
		code = errorCodeSearchAlreadyActive
	case codes.FailedPrecondition, codes.Aborted:
		code = errorCodeConfirmationUnavailable
	case codes.Unauthenticated:
		code = errorCodeUnauthenticated
	case codes.DeadlineExceeded:
		code = errorCodeRequestTimedOut
	case codes.Unavailable:
		code = errorCodeServiceUnavailable
	}
	return event{Type: eventTypeError, Code: code, Message: status.Convert(err).Message()}
}
