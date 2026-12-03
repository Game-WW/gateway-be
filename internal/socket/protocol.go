package socket

import gamespb "github.com/Game-WW/gateway-be/gen/games"

const channelGame = "game"

type command struct {
	UCI         string               `json:"uci"`
	ExpectedPly uint32               `json:"expected_ply"`
	Channel     string               `json:"channel"`
	GameID      string               `json:"game_id"`
	CommandID   string               `json:"command_id"`
	SearchID    string               `json:"search_id"`
	Accept      bool                 `json:"accept"`
	Type        commandType          `json:"type"`
	TimeControl *gamespb.TimeControl `json:"time_control"`
}
type clockState struct {
	WhiteMS         int64 `json:"white_ms"`
	BlackMS         int64 `json:"black_ms"`
	TurnStartedAtMS int64 `json:"turn_started_at_ms"`
	ServerTimeMS    int64 `json:"server_time_ms"`
}

type event struct {
	Clock         *clockState `json:"clock,omitempty"`
	Moves         []string    `json:"moves,omitempty"`
	Ply           *uint32     `json:"ply,omitempty"`
	LastMoveUCI   string      `json:"last_move_uci,omitempty"`
	CommandID     string      `json:"command_id,omitempty"`
	Channel       string      `json:"channel"`
	FinalGame     *finalGame  `json:"final_game,omitempty"`
	Status        string      `json:"status,omitempty"`
	FEN           string      `json:"fen,omitempty"`
	Result        string      `json:"result,omitempty"`
	DrawOfferedBy color       `json:"draw_offered_by,omitempty"`
	SearchID      string      `json:"search_id,omitempty"`
	ReadyCount    uint32      `json:"ready_count,omitempty"`
	Type          eventType   `json:"type"`
	GameID        string      `json:"game_id,omitempty"`
	Color         color       `json:"color,omitempty"`
	Code          errorCode   `json:"code,omitempty"`
	OpponentID    string      `json:"opponent_id,omitempty"`
	Message       string      `json:"message,omitempty"`
}

type commandType string

const (
	commandTypeStartSearch  commandType = "start_search"
	commandTypeCancelSearch commandType = "cancel_search"
	commandTypeConfirmMatch commandType = "confirm_match"
	commandTypeJoinSession  commandType = "join_session"
	commandTypePlayMove     commandType = "play_move"
	commandTypeResign       commandType = "resign"
	commandTypeOfferDraw    commandType = "offer_draw"
	commandTypeRespondDraw  commandType = "respond_draw"
)

type eventType string

const (
	eventTypeSearchStarted        eventType = "search_started"
	eventTypeOpponentFound        eventType = "opponent_found"
	eventTypeConfirmationUpdated  eventType = "confirmation_updated"
	eventTypeConfirmationTimedOut eventType = "confirmation_timed_out"
	eventTypeMatchFound           eventType = "match_found"
	eventTypeSearchCancelled      eventType = "search_cancelled"
	eventTypeError                eventType = "error"
	eventTypeGameState            eventType = "game_state"
	eventTypeSessionError         eventType = "session_error"
)

type errorCode string

const (
	errorCodeInvalidTimeControl      errorCode = "invalid_time_control"
	errorCodeSearchAlreadyActive     errorCode = "search_already_active"
	errorCodeSearchNotActive         errorCode = "search_not_active"
	errorCodeConfirmationUnavailable errorCode = "confirmation_unavailable"
	errorCodeUnauthenticated         errorCode = "unauthenticated"
	errorCodeRequestTimedOut         errorCode = "request_timed_out"
	errorCodeServiceUnavailable      errorCode = "service_unavailable"
	errorCodeUnknownCommand          errorCode = "unknown_command"
	errorCodeRateLimited             errorCode = "rate_limited"
	errorCodeInternal                errorCode = "internal_error"
	errorCodeGameUnavailable         errorCode = "game_unavailable"
)

type color string

func searchEventType(reply *gamespb.SearchGameEvent) eventType {
	switch reply.GetKind() {
	case gamespb.SearchGameEventKind_SEARCH_GAME_EVENT_KIND_SEARCH_STARTED:
		return eventTypeSearchStarted
	case gamespb.SearchGameEventKind_SEARCH_GAME_EVENT_KIND_OPPONENT_FOUND:
		return eventTypeOpponentFound
	case gamespb.SearchGameEventKind_SEARCH_GAME_EVENT_KIND_CONFIRMATION_UPDATED:
		return eventTypeConfirmationUpdated
	case gamespb.SearchGameEventKind_SEARCH_GAME_EVENT_KIND_CONFIRMATION_TIMED_OUT:
		return eventTypeConfirmationTimedOut
	case gamespb.SearchGameEventKind_SEARCH_GAME_EVENT_KIND_MATCH_FOUND:
		return eventTypeMatchFound
	default:
		return ""
	}
}
