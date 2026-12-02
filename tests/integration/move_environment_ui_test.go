package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/bidirekt/broker/internal/model"
)

const (
	moveEnvironmentUiReaderEmail    = "move-environment-reader@x.com"
	moveEnvironmentUiReaderPassword = "move-environment-reader-correct-horse"
	moveEnvironmentUiNoAccess       = "<h1>you don&#39;t have access</h1>"
	moveEnvironmentUiNotFound       = "<h1>Not Found</h1>"
)

var moveEnvironmentUiRowName = regexp.MustCompile(`<td data-l="Environment"><a class="name" href="/environments/\d+">([^<]+)</a></td>`)

func (this *IntegrationSuite) moveEnvironmentUiCreate(names ...string) map[string]int64 {
	ids := make(map[string]int64, len(names))
	for _, name := range names {
		status, response := this.post("/api/environments", `{"environment":"`+name+`"}`)
		this.Require().Equal(http.StatusOK, status, response)

		var id int64
		this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))
		ids[name] = id
	}

	return ids
}

func (this *IntegrationSuite) moveEnvironmentUiPost(sessionCookie string, id int64, direction string) (status int, header http.Header, body string) {
	_, _, page := this.getPage("/environments", sessionCookie)

	return this.postForm(moveEnvironmentUiPath(id, direction), sessionCookie, this.csrfTokenFrom(page), url.Values{})
}

func (this *IntegrationSuite) moveEnvironmentUiOrder() []string {
	_, _, body := this.getPage("/environments", this.signInAsUser(suiteWriterEmail, suiteWriterPassword))

	var names []string
	for _, match := range moveEnvironmentUiRowName.FindAllStringSubmatch(body, -1) {
		names = append(names, match[1])
	}

	return names
}

func moveEnvironmentUiPath(id int64, direction string) string {
	return "/environments/" + strconv.FormatInt(id, 10) + "/" + direction
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_UpSwapsWithTheOneBeforeAndRedirectsToTheList() {
	ids := this.moveEnvironmentUiCreate("dev", "production", "staging")

	status, header, _ := this.moveEnvironmentUiPost(this.signInAsUser(suiteWriterEmail, suiteWriterPassword), ids["staging"], "move-up")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/environments", header.Get("Location"))
	this.Equal([]string{"dev", "staging", "production"}, this.moveEnvironmentUiOrder())
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_DownSwapsWithTheOneAfter() {
	ids := this.moveEnvironmentUiCreate("staging", "dev", "production")

	status, _, _ := this.moveEnvironmentUiPost(this.signInAsUser(suiteWriterEmail, suiteWriterPassword), ids["staging"], "move-down")

	this.Equal(http.StatusSeeOther, status)
	this.Equal([]string{"dev", "staging", "production"}, this.moveEnvironmentUiOrder())
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_TheFirstCannotGoUpAndTheLastCannotGoDown() {
	ids := this.moveEnvironmentUiCreate("dev", "staging", "production")
	cookie := this.signInAsUser(suiteWriterEmail, suiteWriterPassword)

	_, _, body := this.getPage("/environments", cookie)
	this.NotContains(body, moveEnvironmentUiPath(ids["dev"], "move-up"))
	this.Contains(body, moveEnvironmentUiPath(ids["dev"], "move-down"))
	this.Contains(body, moveEnvironmentUiPath(ids["staging"], "move-up"))
	this.Contains(body, moveEnvironmentUiPath(ids["staging"], "move-down"))
	this.Contains(body, moveEnvironmentUiPath(ids["production"], "move-up"))
	this.NotContains(body, moveEnvironmentUiPath(ids["production"], "move-down"))
	this.Contains(body, `<button type="submit" class="btn sm" aria-label="Move staging up">↑</button>`)
	this.Contains(body, `<button type="submit" class="btn sm" aria-label="Move staging down">↓</button>`)
	this.Equal(2, strings.Count(body, `aria-disabled="true" aria-hidden="true"`))

	upStatus, _, _ := this.moveEnvironmentUiPost(cookie, ids["dev"], "move-up")
	downStatus, _, _ := this.moveEnvironmentUiPost(cookie, ids["production"], "move-down")

	this.Equal(http.StatusSeeOther, upStatus)
	this.Equal(http.StatusSeeOther, downStatus)
	this.Equal([]string{"dev", "staging", "production"}, this.moveEnvironmentUiOrder())
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_ShowsTheConfiguredOrderSubtitle() {
	this.moveEnvironmentUiCreate("dev")

	_, _, body := this.getPage("/environments", this.signInAsUser(suiteWriterEmail, suiteWriterPassword))

	this.Contains(body, `<p class="sub">In the order a version goes through them. Compatibility and the Overview flow follow this order.</p>`)
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_AReadUserIsForbiddenAndSeesNoButtons() {
	ids := this.moveEnvironmentUiCreate("dev", "staging")
	this.createActiveUser(moveEnvironmentUiReaderEmail, model.PermissionRead, moveEnvironmentUiReaderPassword)
	cookie := this.signInAsUser(moveEnvironmentUiReaderEmail, moveEnvironmentUiReaderPassword)

	_, _, list := this.getPage("/environments", cookie)
	this.NotContains(list, "move-up")
	this.NotContains(list, "move-down")
	this.Contains(list, `<td data-l="Order"><div class="ord"><span class="pos">2</span></div></td>`)

	status, _, body := this.moveEnvironmentUiPost(cookie, ids["staging"], "move-up")

	this.Equal(http.StatusForbidden, status)
	this.Contains(body, moveEnvironmentUiNoAccess)
	this.Equal([]string{"dev", "staging"}, this.moveEnvironmentUiOrder())
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_AnUnknownIdIsNotFound() {
	this.moveEnvironmentUiCreate("dev")
	cookie := this.signInAsUser(suiteWriterEmail, suiteWriterPassword)

	for _, path := range []string{"/environments/999/move-up", "/environments/999/move-down", "/environments/abc/move-up"} {
		_, _, page := this.getPage("/environments", cookie)
		status, _, body := this.postForm(path, cookie, this.csrfTokenFrom(page), url.Values{})

		this.Equal(http.StatusNotFound, status, path)
		this.Contains(body, moveEnvironmentUiNotFound, path)
	}
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_KeepsThePageTheMoveWasMadeFrom() {
	names := make([]string, 27)
	for index := range names {
		names[index] = fmt.Sprintf("env-%02d", index+1)
	}
	ids := this.moveEnvironmentUiCreate(names...)
	cookie := this.signInAsUser(suiteWriterEmail, suiteWriterPassword)

	_, _, page := this.getPage("/environments?page=2", cookie)
	this.Contains(page, `<form method="post" action="`+moveEnvironmentUiPath(ids["env-27"], "move-up")+`"><input type="hidden" name="page" value="2">`)

	status, header, _ := this.postForm(moveEnvironmentUiPath(ids["env-27"], "move-up"), cookie, this.csrfTokenFrom(page), url.Values{"page": {"2"}})

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/environments?page=2", header.Get("Location"))
}

func (this *IntegrationSuite) TestMoveEnvironmentUi_GoesToTheBareListFromTheFirstPageOrAnInvalidPage() {
	ids := this.moveEnvironmentUiCreate("dev", "staging")
	cookie := this.signInAsUser(suiteWriterEmail, suiteWriterPassword)

	for _, raw := range []string{"1", "0", "-2", "02", "abc"} {
		_, _, page := this.getPage("/environments", cookie)
		status, header, _ := this.postForm(moveEnvironmentUiPath(ids["staging"], "move-up"), cookie, this.csrfTokenFrom(page), url.Values{"page": {raw}})

		this.Equal(http.StatusSeeOther, status, raw)
		this.Equal("/environments", header.Get("Location"), raw)
	}
}
