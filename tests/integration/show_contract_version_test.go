package integration_test

import (
	"context"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	contractVersionReaderEmail    = "version-reader@x.com"
	contractVersionReaderPassword = "version-reader-correct-horse"

	contractVersionConsumesSource = "/home/runner/work/version_web/contracts/consumes.yaml"
	contractVersionSchemasSource  = "contracts/schemas.yaml"
)

const contractVersionProviderContract = `contract: bidirekt
provides:
  rest:
    /pets:
      get:
        responses:
          200: Pet
schemas:
  Pet:
    type: object
    properties:
      id: { type: string }
`

const contractVersionConsumesFile = `# reads <pets> & "owners"
contract: bidirekt
consumes:
  version_api:
    rest:
      /pets:
        get:
          responses:
            200: Pet

      /owners:
        get:
          responses:
            200: ~
`

const contractVersionSchemasFile = `contract: bidirekt
schemas:
  Pet:
    type: object
    properties:
      id: { type: string }
      status: { type: string }`

var (
	contractVersionCodeBlock = regexp.MustCompile(`(?s)<pre class="code">(.*?)</pre>`)
	contractVersionCodeLine  = regexp.MustCompile(`(?s)<span class="l">(.*?)</span>`)
)

func (this *IntegrationSuite) mustPostForContractVersion(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) deployForContractVersion(participant, version, environment string) {
	this.mustPostForContractVersion("/api/deployments",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)
}

func (this *IntegrationSuite) checkForContractVersion(participant, version, environment string) (checkID int64) {
	this.mustPostForContractVersion("/api/can-i-deploy",
		`{"participant":"`+participant+`","version":"`+version+`","environment":"`+environment+`"}`)

	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	return checkID
}

func (this *IntegrationSuite) publishForContractVersion() {
	for _, environment := range []string{"production", "staging"} {
		this.mustPostForContractVersion("/api/environments", `{"environment":"`+environment+`"}`)
	}
	for _, participant := range []string{"version_api", "version_web"} {
		this.mustPostForContractVersion("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.mustPostForContractVersion("/api/contracts", this.publishBody("version_api", "1.0.0",
		contractFragment{"contract.yaml", contractVersionProviderContract}))
	this.deployForContractVersion("version_api", "1.0.0", "production")
	this.mustPostForContractVersion("/api/contracts", this.publishBody("version_web", "release/2.0",
		contractFragment{contractVersionConsumesSource, contractVersionConsumesFile},
		contractFragment{contractVersionSchemasSource, contractVersionSchemasFile},
	))
}

const contractVersionPath = "/participants/version_web/versions/release%2F2.0"

func (this *IntegrationSuite) TestShowContractVersion_ShowsTheFilesExactlyAsPublished() {
	this.publishForContractVersion()

	status, header, body := this.getPage(contractVersionPath, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Equal("no-store", header.Get("Cache-Control"))
	this.Contains(body, `<h1><span class="name">version_web</span> <span class="ver">release/2.0</span> <span class="latest">newest</span></h1>`)
	this.Contains(body, `<p class="sub">Published <time class="time" datetime="`)
	this.Regexp(`<p class="sub">Published <time class="time" datetime="[^"]+Z" title="\d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC">\d{4}-\d{2}-\d{2} \d{2}:\d{2} UTC</time> <span class="time">· just now</span></p>`, body)
	this.Contains(body, `<h2 class="h2">Contract <span class="muted">· exactly as published</span></h2><span class="muted">2 files</span>`)

	this.Contains(body, `<span class="path">`+contractVersionConsumesSource+`</span><span class="muted">14 lines · select the text to copy</span>`)
	this.Contains(body, `<span class="path">`+contractVersionSchemasSource+`</span><span class="muted">7 lines · select the text to copy</span>`)
	this.Less(strings.Index(body, `<span class="path">`+contractVersionConsumesSource), strings.Index(body, `<span class="path">`+contractVersionSchemasSource))

	blocks := contractVersionCodeBlock.FindAllStringSubmatch(body, -1)
	this.Require().Len(blocks, 2)
	for index, expected := range []string{contractVersionConsumesFile, contractVersionSchemasFile} {
		var content strings.Builder
		lines := contractVersionCodeLine.FindAllStringSubmatch(blocks[index][1], -1)
		for _, line := range lines {
			content.WriteString(html.UnescapeString(line[1]))
		}
		this.Equal(expected, content.String(), "file %d", index)
		this.Equal(strings.Count(blocks[index][1], `<span class="l">`), len(lines))
	}
	this.Contains(body, `<span class="l"># reads &lt;pets&gt; &amp; &#34;owners&#34;`+"\n"+`</span>`)
	this.Contains(body, `<span class="l">`+"\n"+`</span>`)
	this.NotContains(body, `class="k"`)
	this.NotContains(body, `class="s"`)
}

func (this *IntegrationSuite) TestShowContractVersion_BreadcrumbsLinkToTheParticipantsAndTheParticipant() {
	this.publishForContractVersion()

	status, _, body := this.getPage(contractVersionPath, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<nav class="crumbs" aria-label="Breadcrumbs"><a href="/participants">participants</a><span aria-hidden="true">/</span><a href="/participants/version_web">version_web</a><span aria-hidden="true">/</span><span aria-current="page">release/2.0</span></nav>`)
}

func (this *IntegrationSuite) environmentPathForContractVersion(name string) string {
	var id int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))

	return "/environments/" + strconv.FormatInt(id, 10)
}

func (this *IntegrationSuite) TestShowContractVersion_OnlyTheNewestVersionIsTaggedNewest() {
	this.publishForContractVersion()
	this.mustPostForContractVersion("/api/contracts", this.publishBody("version_web", "3.0.0",
		contractFragment{contractVersionConsumesSource, contractVersionConsumesFile},
		contractFragment{contractVersionSchemasSource, contractVersionSchemasFile + "\n      name: { type: string }"},
	))
	cookie := this.signInAsAdmin()

	_, _, older := this.getPage(contractVersionPath, cookie)
	_, _, newest := this.getPage("/participants/version_web/versions/3.0.0", cookie)

	this.Contains(older, `<h1><span class="name">version_web</span> <span class="ver">release/2.0</span></h1>`)
	this.Contains(newest, `<h1><span class="name">version_web</span> <span class="ver">3.0.0</span> <span class="latest">newest</span></h1>`)
}

func (this *IntegrationSuite) TestShowContractVersion_EachEnvironmentShowsTheFirstStateThatHolds() {
	this.publishForContractVersion()
	for _, environment := range []string{"development", "qa", "sandbox"} {
		this.mustPostForContractVersion("/api/environments", `{"environment":"`+environment+`"}`)
	}
	this.mustPostForContractVersion("/api/contracts", this.publishBody("version_web", "3.0.0",
		contractFragment{contractVersionConsumesSource, contractVersionConsumesFile},
		contractFragment{contractVersionSchemasSource, contractVersionSchemasFile + "\n      name: { type: string }"},
	))
	this.deployForContractVersion("version_web", "release/2.0", "staging")
	this.deployForContractVersion("version_web", "release/2.0", "development")
	this.deployForContractVersion("version_web", "3.0.0", "development")
	blockedID := this.checkForContractVersion("version_web", "release/2.0", "production")
	_, err := this.Pool.Exec(context.Background(), `
		INSERT INTO compatibility_checks (participant_id, participant_name, contract_id, version, environment_id, environment_name, deployable)
		SELECT cv.participant_id, cv.participant_name, cv.contract_id, cv.version, e.id, e.name, true
		FROM contract_versions cv, environments e
		WHERE cv.version = 'release/2.0' AND e.name = 'qa'`)
	this.Require().NoError(err)
	var readyID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&readyID))

	status, _, body := this.getPage(contractVersionPath, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<h2 class="h2">In each environment</h2>`)
	rows := map[string]string{}
	var order []string
	for _, row := range strings.Split(body, "<tr>")[2:] {
		for _, environment := range []string{"production", "staging", "development", "qa", "sandbox"} {
			if strings.Contains(row, `href="`+this.environmentPathForContractVersion(environment)+`">`+environment+`</a></th>`) {
				rows[environment] = row
				order = append(order, environment)
			}
		}
	}
	this.Equal([]string{"production", "staging", "development", "qa", "sandbox"}, order)
	this.Contains(rows["production"], `<a class="mx-st bad" href="/checks/`+strconv.FormatInt(blockedID, 10)+`">`)
	this.Contains(rows["production"], `Blocked</a><span class="mx-why">breaks <span class="name">version_api</span></span><span class="mx-why">not deployed · checked <time`)
	this.Contains(rows["staging"], `Deployed</span><span class="mx-why">deployed <time`)
	this.Contains(rows["development"], `Not deployed</span><span class="mx-why">ran here before · running <span class="ver">3.0.0</span></span>`)
	this.Contains(rows["qa"], `<a class="mx-st ready" href="/checks/`+strconv.FormatInt(readyID, 10)+`">`)
	this.Contains(rows["qa"], `Can deploy</a><span class="mx-why">not deployed · checked <time`)
	this.Contains(rows["sandbox"], `Not checked yet</span><span class="mx-why">not deployed</span>`)
	this.NotContains(body, `Deployment history`)
	this.NotContains(body, `All checks`)
	this.NotContains(body, `class="pager"`)
}

func (this *IntegrationSuite) TestShowContractVersion_DeployedNowSaysWhenItWasDeployed() {
	this.publishForContractVersion()
	this.deployForContractVersion("version_web", "release/2.0", "staging")
	for _, table := range []string{"deployments", "current_deployments"} {
		_, err := this.Pool.Exec(context.Background(), `UPDATE `+table+` SET deployed_at = now() - interval '7 days'`)
		this.Require().NoError(err)
	}

	_, _, body := this.getPage(contractVersionPath, this.signInAsAdmin())

	this.Regexp(`Deployed</span><span class="mx-why">deployed <time[^>]*>7 days ago</time></span>`, body)
	this.NotContains(body, `since <time`)
}

func (this *IntegrationSuite) TestShowContractVersion_UnknownOrUnreadableVersionIsNotFound() {
	this.publishForContractVersion()
	cookie := this.signInAsAdmin()

	for _, path := range []string{
		"/participants/version_web/versions/9.9.9",
		"/participants/version_web/versions/release",
		"/participants/version_api/versions/release%2F2.0",
		"/participants/ghost/versions/1.0.0",
		"/participants/version_web/versions/%00",
		"/participants/version_web/versions/release%2F2.0%00",
		"/participants/version_web/versions/%FF",
	} {
		status, header, body := this.getPage(path, cookie)
		this.Equal(http.StatusNotFound, status, path)
		this.Equal("text/html; charset=utf-8", header.Get("Content-Type"), path)
		this.Contains(body, `<div class="code-n">404</div>`, path)
	}
	_, _, missing := this.getPage("/participants/version_web/versions/9.9.9", cookie)
	this.Contains(missing, "<h1>No version 9.9.9 of version_web</h1>")
	this.Contains(missing, `<a class="btn primary" href="/participants">Back to participants</a>`)
}

func (this *IntegrationSuite) TestShowContractVersion_ReadUserSeesThePageWithoutWriteActions() {
	this.publishForContractVersion()
	this.checkForContractVersion("version_web", "release/2.0", "production")
	this.createActiveUser(contractVersionReaderEmail, model.PermissionRead, contractVersionReaderPassword)

	status, _, body := this.getPage(contractVersionPath, this.signInAsUser(contractVersionReaderEmail, contractVersionReaderPassword))

	this.Require().Equal(http.StatusOK, status, body)
	this.Contains(body, `<span class="path">`+contractVersionSchemasSource+`</span>`)
	this.Equal(1, strings.Count(body, `method="post"`))
	this.Contains(body, `<form method="post" action="/sign-out">`)
}

func (this *IntegrationSuite) TestShowContractVersion_SignedOutIsRedirectedToSignIn() {
	this.publishForContractVersion()

	status, header, _ := this.getPage(contractVersionPath, "")

	this.Equal(http.StatusSeeOther, status)
	this.Equal("/sign-in?next=%2Fparticipants%2Fversion_web%2Fversions%2Frelease%252F2.0", header.Get("Location"))
}
