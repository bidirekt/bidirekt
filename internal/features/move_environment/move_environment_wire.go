package move_environment

import "strconv"

const (
	environmentIDParam = "id"
	pageParam          = "page"

	environmentsPath = "/environments"
)

func environmentsPathFor(page int64, ok bool) string {
	if !ok || page <= 1 {
		return environmentsPath
	}

	return environmentsPath + "?" + pageParam + "=" + strconv.FormatInt(page, 10)
}
