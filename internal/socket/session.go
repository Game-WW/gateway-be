package socket

import (
	"context"
	"log"

	gamespb "github.com/Game-WW/gateway-be/gen/games"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *gameHandler) joinSession(gameID string) {
	s.sessionMu.Lock()
	if !s.sessionClosed && s.session != nil && s.sessionGameID == gameID {
		if s.sessionState.Type == eventTypeGameState {
			s.send(s.sessionState)
		}
		s.sessionMu.Unlock()
		return
	}
	if !s.allowStream() {
		s.sessionMu.Unlock()
		s.send(event{Type: eventTypeSessionError, GameID: gameID, Code: errorCodeRateLimited, Message: "too many stream requests"})
		return
	}
	s.sessionVersion++
	version := s.sessionVersion
	s.session = nil
	s.sessionGameID = ""
	s.sessionState = event{}
	s.sessionClosed = true
	s.sessionMu.Unlock()
	if s.cancelSession != nil {
		s.cancelSession()
	}

	ctx, cancel := context.WithCancel(s.conn.ctx)
	s.cancelSession = cancel
	stream, err := s.client.StreamSession(ctx)
	if err == nil {
		err = stream.Send(&gamespb.StreamSessionRequest{Command: &gamespb.StreamSessionRequest_Join{
			Join: &gamespb.JoinSession{GameId: gameID},
		}})
	}
	if err != nil {
		cancel()
		s.cancelSession = nil
		log.Printf("join game session %s failed: %v", gameID, err)
		s.sendSessionEvent(version, sessionTransportError(gameID, err), true)
		return
	}

	s.sessionMu.Lock()
	s.session = stream
	s.sessionGameID = gameID
	s.sessionClosed = false
	s.sessionMu.Unlock()
	s.conn.run(func() {
		defer cancel()
		s.forwardSession(ctx, gameID, stream, version)
	})
}

func (s *gameHandler) forwardSession(ctx context.Context, gameID string, stream gamespb.GamesService_StreamSessionClient, version uint64) {
	defer s.finishSession(version)
	for {
		reply, err := stream.Recv()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("game session %s disconnected: %v", gameID, err)
			s.sendSessionEvent(version, sessionTransportError(gameID, err), true)
			return
		}
		if rejected := reply.GetCommandRejected(); rejected != nil {
			log.Printf("game command rejected for %s: %s", gameID, rejected.GetReason())
			if s.sendSessionEvent(version, event{Type: eventTypeSessionError, GameID: gameID, CommandID: reply.GetCommandId(), Message: commandRejectedMessage(rejected.GetReason())}, false) != nil {
				return
			}
		}
		if game := reply.GetGame(); game != nil {
			ply := game.GetPly()
			update := event{
				Moves:         game.GetMoves(),
				Ply:           &ply,
				LastMoveUCI:   game.GetLastMoveUci(),
				Type:          eventTypeGameState,
				GameID:        game.GetId(),
				Status:        gameStatus(game.GetStatus()),
				Result:        gameResult(game.GetResult()),
				FEN:           game.GetFen(),
				DrawOfferedBy: gameColor(game.GetDrawOfferedBy()),
			}
			if clock := game.GetClock(); clock != nil {
				update.Clock = &clockState{WhiteMS: clock.GetWhiteMs(), BlackMS: clock.GetBlackMs(), TurnStartedAtMS: clock.GetTurnStartedAtMs()}
			}
			finished := game.GetStatus() == gamespb.GameStatus_GAME_STATUS_FINISHED
			if finished {
				update.FinalGame = toFinalGame(game)
			}
			if s.sendSessionEvent(version, update, finished) != nil || finished {
				return
			}
		} else if reply.GetCommandRejected() == nil {
			log.Printf("unknown game session response for %s: %T", gameID, reply.GetEvent())
		}
	}
}

func (s *gameHandler) playMove(gameID, commandID, uci string, expectedPly uint32) {
	s.sendSessionCommand(gameID, commandID, &gamespb.StreamSessionRequest{Command: &gamespb.StreamSessionRequest_Move{
		Move: &gamespb.PlayMove{CommandId: commandID, Uci: uci, ExpectedPly: expectedPly},
	}}, "could not send move")
}

func (s *gameHandler) resign(gameID, commandID string) {
	s.sendSessionCommand(gameID, commandID, &gamespb.StreamSessionRequest{Command: &gamespb.StreamSessionRequest_Resign{
		Resign: &gamespb.Resign{CommandId: commandID},
	}}, "could not send resignation")
}

func (s *gameHandler) offerDraw(gameID, commandID string) {
	s.sendSessionCommand(gameID, commandID, &gamespb.StreamSessionRequest{Command: &gamespb.StreamSessionRequest_OfferDraw{
		OfferDraw: &gamespb.OfferDraw{CommandId: commandID},
	}}, "could not send draw offer")
}

func (s *gameHandler) respondDraw(gameID, commandID string, accept bool) {
	s.sendSessionCommand(gameID, commandID, &gamespb.StreamSessionRequest{Command: &gamespb.StreamSessionRequest_RespondDraw{
		RespondDraw: &gamespb.RespondDraw{CommandId: commandID, Accept: accept},
	}}, "could not respond to draw offer")
}

func (s *gameHandler) sendSessionCommand(gameID, commandID string, request *gamespb.StreamSessionRequest, sendError string) {
	s.sessionMu.Lock()
	version := s.sessionVersion
	stream := s.session
	sameGame := gameID == s.sessionGameID
	closed := s.sessionClosed
	s.sessionMu.Unlock()
	if closed {
		s.sendSessionEvent(version, event{Type: eventTypeSessionError, GameID: gameID, Message: "game session is no longer active"}, false)
		return
	}
	if stream == nil || !sameGame || commandID == "" {
		s.sendSessionEvent(version, event{Type: eventTypeSessionError, GameID: gameID, Message: "join the game session first"}, false)
		return
	}
	if err := stream.Send(request); err != nil {
		s.sendSessionEvent(version, event{Type: eventTypeSessionError, GameID: gameID, Message: sendError}, false)
	}
}

func (s *gameHandler) sendSessionEvent(version uint64, e event, finished bool) error {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	if s.sessionVersion != version {
		return context.Canceled
	}
	if finished {
		s.sessionClosed = true
	}
	if e.Type == eventTypeGameState && !finished {
		s.sessionState = e
	}
	return s.send(e)
}

func (s *gameHandler) finishSession(version uint64) {
	s.sessionMu.Lock()
	if s.sessionVersion == version {
		s.sessionClosed = true
	}
	s.sessionMu.Unlock()
}

func sessionTransportError(gameID string, err error) event {
	e := event{Type: eventTypeSessionError, GameID: gameID, Message: "game session disconnected"}
	switch status.Code(err) {
	case codes.NotFound, codes.PermissionDenied, codes.InvalidArgument, codes.FailedPrecondition:
		e.Code = errorCodeGameUnavailable
		e.Message = "game unavailable"
	case codes.AlreadyExists:
		e.Message = "game session already joined"
	}
	return e
}

func commandRejectedMessage(reason gamespb.CommandRejected_Reason) string {
	switch reason {
	case gamespb.CommandRejected_REASON_GAME_NOT_IN_PROGRESS:
		return "game is not in progress"
	case gamespb.CommandRejected_REASON_NOT_YOUR_TURN:
		return "not your turn"
	case gamespb.CommandRejected_REASON_ILLEGAL_MOVE:
		return "illegal move"
	case gamespb.CommandRejected_REASON_STALE_POSITION:
		return "game position changed"
	case gamespb.CommandRejected_REASON_NO_ACTIVE_DRAW_OFFER:
		return "no active draw offer"
	case gamespb.CommandRejected_REASON_INVALID_ACTION:
		return "action is not available"
	default:
		return "command rejected"
	}
}
