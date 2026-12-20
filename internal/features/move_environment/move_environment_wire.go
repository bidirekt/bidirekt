package move_environment

import "strconv"

const (
	environmentIDParam = "id"
	pageParam          = "page"

	environmentsPath = "/environments"

	EnvironmentMovedMessage            = "environment moved"
	MoveEnvironmentInvalidInputMessage = "move environment invalid input"
	EnvironmentNotFoundMessage         = "environment not found"
)

var directions = map[string]MoveEnvironmentDirection{
	"up":   MoveUp,
	"down": MoveDown,
}

type MoveEnvironmentRequestBody struct {
	ID        int64  `json:"id"`
	Direction string `json:"direction"`
}

type MoveEnvironmentResponseBody struct {
	Message string `json:"message"`
}

func environmentsPathFor(page int64, ok bool) string {
	if !ok || page <= 1 {
		return environmentsPath
	}

	return environmentsPath + "?" + pageParam + "=" + strconv.FormatInt(page, 10)
}
