package issue_link

const (
	LinkIssuedMessage            = "link issued"
	LinkGoneMessage              = "this link is gone, used or expired"
	IssueLinkInvalidInputMessage = "issue link invalid input"
)

type IssueLinkRequestBody struct {
	LinkID int64 `json:"linkId"`
}

type LinkIssuedResponseBody struct {
	Message string `json:"message"`
	Token   string `json:"token"`
}
