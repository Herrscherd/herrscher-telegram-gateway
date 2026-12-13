package telegram

import "strconv"

const principalPrefix = gatewayKind + ":"

func principalOf(userID int64) string {
	return principalPrefix + strconv.FormatInt(userID, 10)
}
