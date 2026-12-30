package integration_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/url"
)

const participantNamePathNotFound = "<h1>Not Found</h1>"

func (this *IntegrationSuite) sendRawParticipantNamePathRequest(request string) (status int, header http.Header, body string) {
	client, server := net.Pipe()
	served := make(chan error, 1)
	go func() { served <- this.Components.Server.Server().ServeConn(server) }()
	defer func() {
		_ = client.Close()
		<-served
	}()
	go func() { _, _ = client.Write([]byte(request)) }()

	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	this.Require().NoError(err)
	content, err := io.ReadAll(response.Body)
	this.Require().NoError(err)

	return response.StatusCode, response.Header, string(content)
}

func (this *IntegrationSuite) TestParticipantNamePath_AnInvalidUTF8ByteInTheNameIsNotFoundOnEveryRoute() {
	signedInWith := func(sessionCookie string) string {
		return "Host: localhost:8080\r\n" +
			"Accept: text/html\r\n" +
			"Cookie: " + suiteSessionCookieName + "=" + sessionCookie + "\r\n"
	}
	signedIn := signedInWith(this.signInAsUser(suiteWriterEmail, suiteWriterPassword))
	signedInAsAdmin := signedInWith(this.signInAsAdmin())

	routes := []struct {
		name    string
		request string
	}{
		{"overview", "GET /participants/pets\xff HTTP/1.1\r\n" + signedIn + "\r\n"},
		{"versions", "GET /participants/pets\xff/versions HTTP/1.1\r\n" + signedIn + "\r\n"},
		{"deployments", "GET /participants/pets\xff/deployments HTTP/1.1\r\n" + signedIn + "\r\n"},
		{"checks", "GET /participants/pets\xff/checks HTTP/1.1\r\n" + signedIn + "\r\n"},
		{"version", "GET /participants/pets\xff/versions/1.0.0 HTTP/1.1\r\n" + signedIn + "\r\n"},
		{"delete", "GET /participants/pets\xff/delete HTTP/1.1\r\n" + signedInAsAdmin + "\r\n"},
		{"decommission", "GET /participants/pets\xff/environments/1/decommission HTTP/1.1\r\n" + signedInAsAdmin + "\r\n"},
		{"reactivate", "GET /participants/pets\xff/decommissions/1/reactivate HTTP/1.1\r\n" + signedInAsAdmin + "\r\n"},
	}

	for _, route := range routes {
		this.Run(route.name, func() {
			status, header, body := this.sendRawParticipantNamePathRequest(route.request)

			this.Equal(http.StatusNotFound, status)
			this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
			this.Contains(body, participantNamePathNotFound)
		})
	}
}

func (this *IntegrationSuite) TestParticipantNamePath_TheRenameRouteIsNotFound() {
	status, response := this.post("/api/participants", `{"participant":"pets"}`)
	this.Require().Equal(http.StatusOK, status, response)
	sessionCookie := this.signInAsUser(suiteWriterEmail, suiteWriterPassword)

	status, header, body := this.getPage("/participants/pets/rename", sessionCookie)

	this.Equal(http.StatusNotFound, status)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Contains(body, participantNamePathNotFound)

	_, _, participantsPage := this.getPage("/participants", sessionCookie)
	status, header, body = this.postForm("/participants/pets/rename", sessionCookie, this.csrfTokenFrom(participantsPage), url.Values{"name": {"spirit"}})

	this.Equal(http.StatusNotFound, status)
	this.Equal("text/html; charset=utf-8", header.Get("Content-Type"))
	this.Contains(body, participantNamePathNotFound)
}
