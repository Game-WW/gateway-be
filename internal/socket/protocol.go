package socket

import gamespb "github.com/Game-WW/gateway-be/gen/games"

type commandType string

const (
	commandTypeStartSearch  commandType = "start_search"
	commandTypeCancelSearch commandType = "cancel_search"
	commandTypeConfirmMatch commandType = "confirm_match"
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
)

type errorCode string

const (
	errorCodeInvalidTimeControl      errorCode = "invalid_time_control"
	errorCodeSearchAlreadyActive     errorCode = "search_already_active"
	errorCodeConfirmationUnavailable errorCode = "confirmation_unavailable"
	errorCodeUnauthenticated         errorCode = "unauthenticated"
	errorCodeRequestTimedOut         errorCode = "request_timed_out"
	errorCodeServiceUnavailable      errorCode = "service_unavailable"
	errorCodeUnknownCommand          errorCode = "unknown_command"
	errorCodeInternal                errorCode = "internal_error"
)

type color string

const (
	colorWhite color = "white"
	colorBlack color = "black"
)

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
		return eventType(reply.GetType())
	}
}
