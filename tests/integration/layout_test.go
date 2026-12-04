package integration_test

import (
	"net/http"
	"regexp"
	"strings"
)

var (
	layoutInlineStyle  = regexp.MustCompile(`<style|\sstyle=`)
	layoutInlineScript = regexp.MustCompile(`<script[^>]*>[^<]`)
	layoutExternalLink = regexp.MustCompile(`(?:src|href)="(?:https?:)?//`)
	layoutMenu         = regexp.MustCompile(`(?s)<nav class="nav" aria-label="Main">.*?</nav>`)
	layoutMenuLink     = regexp.MustCompile(`<a href="([^"]*)"(?: aria-current="page")?>([^<]+)</a>`)
)

const (
	layoutBrand   = `<a class="brand" href="/"><span class="mark" aria-hidden="true">🤝</span>Bidirekt</a>`
	layoutBigMark = `<span class="mark big" aria-hidden="true">🤝</span>`
)

func (this *IntegrationSuite) TestLayout_SignedInPageIsDarkWithTheTopBar() {
	cookie := this.signInAsAdmin()

	status, _, body := this.getPage("/users", cookie)

	this.Equal(http.StatusOK, status)
	this.Contains(body, `<html lang="en" data-theme="dark">`)
	this.Contains(body, `<body class="bk" hx-boost="true" hx-headers='{"X-CSRF-Token": "`)
	this.Contains(body, `<link rel="stylesheet" href="/assets/bundle.css">`)
	this.Contains(body, layoutBrand)
	this.NotContains(body, layoutBigMark)
	this.Contains(body, `<span class="email">`+suiteAdminEmail+`</span>`)
	this.Contains(body, `<button type="submit" class="linkbtn">Sign out</button>`)
	this.Equal([]string{
		"Overview /",
		"Compatibility /compatibility",
		"Participants /participants",
		"Environments /environments",
		"Activity /activity",
		"Users /users",
		"Profile /profile",
	}, this.layoutMenuIn(body))
	this.assertLayoutIsSelfContained(body)
}

func (this *IntegrationSuite) layoutMenuIn(body string) (items []string) {
	menu := layoutMenu.FindString(body)
	this.Require().NotEmpty(menu)
	for _, link := range layoutMenuLink.FindAllStringSubmatch(menu, -1) {
		items = append(items, link[2]+" "+link[1])
	}

	return items
}

func (this *IntegrationSuite) TestLayout_SignedOutPageIsDarkWithOnlyTheBrand() {
	status, _, body := this.getPage("/sign-in", "")

	this.Equal(http.StatusOK, status)
	this.Contains(body, `<html lang="en" data-theme="dark">`)
	this.Contains(body, `<body class="bk" hx-boost="true">`)
	this.Contains(body, `<link rel="stylesheet" href="/assets/bundle.css">`)
	this.Contains(body, layoutBrand)
	this.Contains(body, `<div class="auth-brand">
  `+layoutBigMark+`
  <h1>Sign in to Bidirekt</h1>`)
	this.NotContains(body, `class="nav"`)
	this.NotContains(body, `class="email"`)
	this.assertLayoutIsSelfContained(body)
}

func (this *IntegrationSuite) assertLayoutIsSelfContained(body string) {
	this.NotRegexp(layoutInlineStyle, body)
	this.NotRegexp(layoutInlineScript, body)
	this.Equal(strings.Count(body, "<script"), strings.Count(body, `<script src="/assets/`))
	this.NotRegexp(layoutExternalLink, body)
}
