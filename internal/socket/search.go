package socket

import (
	"context"
	"fmt"
	"io"
	"log"
	"time"

	gamespb "github.com/Game-WW/gateway-be/gen/games"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *gameHandler) startSearch(timeControl *gamespb.TimeControl) {
	if s.cancelSearchFn != nil {
		select {
		case <-s.searchDone:
			s.cancelSearchFn = nil
			s.searchDone = nil
		default:
			s.send(event{Type: eventTypeError, Code: errorCodeSearchAlreadyActive, Message: "search already started"})
			return
		}
	}
	if !s.allowStream() {
		s.sendStreamRateLimit()
		return
	}
	s.searchMu.Lock()
	s.searchVersion++
	version := s.searchVersion
	s.searchID = ""
	s.searchFinished = false
	s.resetConfirmLocked()
	s.searchMu.Unlock()

	ctx, cancel := context.WithCancel(s.conn.ctx)
	s.cancelSearchFn = cancel
	s.searchDone = ctx.Done()
	s.conn.run(func() {
		err := s.forwardSearch(ctx, timeControl, version)
		reportError := err != nil && err != io.EOF && ctx.Err() == nil
		if reportError {
			log.Printf("search stream failed: %v", err)
			s.sendSearchEvent(version, searchErrorEvent(err))
		}
		cancel()
		s.clearSearch(version)
	})
}

func (s *gameHandler) forwardSearch(ctx context.Context, timeControl *gamespb.TimeControl, version uint64) error {
	stream, err := s.client.SearchGame(ctx, &gamespb.SearchGameRequest{TimeControl: timeControl})
	if err != nil {
		return err
	}

	for {
		reply, err := stream.Recv()
		if err != nil {
			return err
		}

		kind := searchEventType(reply)
		if kind == "" {
			return fmt.Errorf("unknown search event (kind=%q search_id=%q)", reply.GetKind().String(), reply.GetSearchId())
		}
		if reply.GetSearchId() != "" && !s.setSearchID(version, reply.GetSearchId()) {
			return io.EOF
		}
		e := event{
			Type:       kind,
			SearchID:   reply.GetSearchId(),
			ReadyCount: reply.GetReadyCount(),
			GameID:     reply.GetGame().GetId(),
			Color:      gameColor(reply.GetColor()),
			OpponentID: reply.GetOpponentId(),
		}
		if err := s.sendSearchEvent(version, e); err != nil {
			return err
		}
		if kind == eventTypeMatchFound {
			return io.EOF
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (s *gameHandler) confirmMatch(searchID string) {
	s.searchMu.Lock()
	if searchID == "" || searchID != s.searchID || s.confirming {
		s.searchMu.Unlock()
		s.send(event{Type: eventTypeError, Code: errorCodeConfirmationUnavailable, Message: "confirmation unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(s.conn.ctx, 10*time.Second)
	version := s.searchVersion
	s.confirming = true
	s.cancelConfirm = cancel
	s.searchMu.Unlock()

	s.conn.run(func() {
		defer cancel()
		_, err := s.client.ConfirmSearch(ctx, &gamespb.ConfirmSearchRequest{SearchId: searchID})
		if err != nil {
			log.Printf("confirm search %q failed: %v", searchID, err)
			s.searchMu.Lock()
			if s.searchVersion == version && s.searchID == searchID {
				s.send(confirmErrorEvent(err))
				s.resetConfirmLocked()
			}
			s.searchMu.Unlock()
		} else {
			s.searchMu.Lock()
			if s.searchVersion == version && s.searchID == searchID {
				s.cancelConfirm = nil
			}
			s.searchMu.Unlock()
		}
	})
}

func (s *gameHandler) cancelSearch() {
	if s.cancelSearchFn == nil {
		s.send(event{Type: eventTypeError, Code: errorCodeSearchNotActive, Message: "no active search"})
		return
	}
	select {
	case <-s.searchDone:
		s.cancelSearchFn = nil
		s.searchDone = nil
		s.send(event{Type: eventTypeError, Code: errorCodeSearchNotActive, Message: "no active search"})
		return
	default:
	}
	s.searchMu.Lock()
	if s.searchFinished {
		s.searchMu.Unlock()
		s.send(event{Type: eventTypeError, Code: errorCodeSearchNotActive, Message: "no active search"})
		return
	}
	s.searchVersion++
	s.searchID = ""
	s.searchFinished = false
	s.resetConfirmLocked()
	s.searchMu.Unlock()
	s.cancelSearchFn()
	s.send(event{Type: eventTypeSearchCancelled})
}

func (s *gameHandler) setSearchID(version uint64, searchID string) bool {
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	if s.searchVersion != version {
		return false
	}
	if s.searchID != "" && s.searchID != searchID {
		s.resetConfirmLocked()
	}
	s.searchID = searchID
	return true
}

func (s *gameHandler) sendSearchEvent(version uint64, e event) error {
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	if s.searchVersion != version {
		return io.EOF
	}
	if err := s.send(e); err != nil {
		return err
	}
	if e.Type == eventTypeOpponentFound || e.Type == eventTypeConfirmationTimedOut || e.Type == eventTypeMatchFound {
		s.resetConfirmLocked()
	}
	if e.Type == eventTypeMatchFound || e.Type == eventTypeError {
		s.searchID = ""
		s.searchFinished = true
	}
	return nil
}

func (s *gameHandler) clearSearch(version uint64) {
	s.searchMu.Lock()
	defer s.searchMu.Unlock()
	if s.searchVersion == version {
		s.searchID = ""
		s.searchFinished = false
		s.resetConfirmLocked()
	}
}

func (s *gameHandler) resetConfirmLocked() {
	if s.cancelConfirm != nil {
		s.cancelConfirm()
		s.cancelConfirm = nil
	}
	s.confirming = false
}

func searchErrorEvent(err error) event {
	code := errorCodeInternal
	message := "internal error"
	switch status.Code(err) {
	case codes.InvalidArgument:
		code = errorCodeInvalidTimeControl
		message = "invalid time control"
	case codes.AlreadyExists:
		code = errorCodeSearchAlreadyActive
		message = "search already started"
	case codes.FailedPrecondition, codes.Aborted:
		code = errorCodeConfirmationUnavailable
		message = "confirmation unavailable"
	case codes.Unauthenticated:
		code = errorCodeUnauthenticated
		message = "authentication required"
	case codes.DeadlineExceeded:
		code = errorCodeRequestTimedOut
		message = "request timed out"
	case codes.Unavailable:
		return event{Type: eventTypeError, Code: errorCodeServiceUnavailable, Message: "game service unavailable"}
	}
	return event{Type: eventTypeError, Code: code, Message: message}
}

func confirmErrorEvent(err error) event {
	code, message := errorCodeConfirmationUnavailable, "confirmation unavailable"
	switch status.Code(err) {
	case codes.Unauthenticated:
		code, message = errorCodeUnauthenticated, "authentication required"
	case codes.DeadlineExceeded:
		code, message = errorCodeRequestTimedOut, "request timed out"
	case codes.Internal:
		code, message = errorCodeInternal, "could not create game"
	case codes.Unavailable:
		code, message = errorCodeServiceUnavailable, "game service unavailable"
	}
	return event{Type: eventTypeError, Code: code, Message: message}
}
