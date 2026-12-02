package socket

import (
	"fmt"
	"strings"

	gamespb "github.com/Game-WW/gateway-be/gen/games"
)

func gameEnum(value fmt.Stringer, prefix string) string {
	name := value.String()
	if !strings.HasPrefix(name, prefix) {
		return "unknown"
	}
	return strings.ToLower(strings.TrimPrefix(name, prefix))
}

func gameStatus(value gamespb.GameStatus) string {
	return gameEnum(value, "GAME_STATUS_")
}

func gameResult(value gamespb.GameResult) string {
	return gameEnum(value, "GAME_RESULT_")
}

func terminationReason(value gamespb.TerminationReason) string {
	return gameEnum(value, "TERMINATION_REASON_")
}

func gameColor(value gamespb.GameColor) color {
	return color(gameEnum(value, "GAME_COLOR_"))
}
