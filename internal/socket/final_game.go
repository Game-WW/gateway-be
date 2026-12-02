package socket

import (
	"time"

	gamespb "github.com/Game-WW/gateway-be/gen/games"
)

type finalGame struct {
	ID                string     `json:"game_id"`
	WhiteUserID       string     `json:"white_user_id"`
	BlackUserID       string     `json:"black_user_id"`
	Status            string     `json:"status"`
	Result            string     `json:"result"`
	TerminationReason string     `json:"termination_reason"`
	FinalFEN          string     `json:"final_fen"`
	Moves             []string   `json:"moves"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
}

func toFinalGame(game *gamespb.Game) *finalGame {
	final := &finalGame{
		ID:                game.GetId(),
		WhiteUserID:       game.GetWhiteUserId(),
		BlackUserID:       game.GetBlackUserId(),
		Status:            gameStatus(game.GetStatus()),
		Result:            gameResult(game.GetResult()),
		TerminationReason: terminationReason(game.GetTerminationReason()),
		FinalFEN:          game.GetFen(),
		Moves:             append([]string{}, game.GetMoves()...),
	}
	if timestamp := game.GetFinishedAt(); timestamp != nil {
		finishedAt := timestamp.AsTime()
		final.FinishedAt = &finishedAt
	}
	return final
}
