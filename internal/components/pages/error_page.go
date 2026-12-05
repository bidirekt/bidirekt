package pages

import "github.com/gofiber/fiber/v3"

type BackLink struct {
	URL   string
	Label string
}

type errorPage struct {
	Status  int
	Message string
	Method  string
	Back    BackLink
}

func RenderError(ctx fiber.Ctx, status int, message string) error {
	return RenderErrorWithBack(ctx, status, message, BackLink{})
}

func RenderErrorWithBack(ctx fiber.Ctx, status int, message string, back BackLink) error {
	return Render(ctx, status, templateFiles, "templates/error.html", errorPage{Status: status, Message: message, Method: ctx.Method(), Back: back})
}
