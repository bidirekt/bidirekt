package pages

import (
	"math"
	"net/url"
	"strconv"

	"github.com/gofiber/fiber/v3"
)

const PageSize = 25

type Pager struct {
	Page        int64
	PageCount   int64
	FirstItem   int
	LastItem    int
	Total       int
	PreviousURL string
	NextURL     string
	Pages       []PageLink
}

type PageLink struct {
	Number  int64
	URL     string
	Current bool
	Gap     bool
}

func RequestedPage(ctx fiber.Ctx, param string) (page int64, ok bool) {
	query := ctx.Request().URI().QueryArgs()
	if !query.Has(param) {
		return 1, true
	}

	return parsePage(string(query.Peek(param)))
}

func parsePage(raw string) (page int64, ok bool) {
	page, ok = ParsePositiveInteger(raw)

	return page, ok && page <= math.MaxInt64/PageSize
}

func Offset(page int64) int {
	return OffsetOfSize(page, PageSize)
}

func OffsetOfSize(page int64, size int) int {
	return int(page-1) * size
}

func NewPager(ctx fiber.Ctx, param string, page int64, total int) (pager Pager, ok bool) {
	return NewPagerOfSize(ctx, param, page, total, PageSize)
}

func NewPagerOfSize(ctx fiber.Ctx, param string, page int64, total, size int) (pager Pager, ok bool) {
	pageCount := max(1, int64((total+size-1)/size))
	if page > pageCount {
		return Pager{}, false
	}

	pager = Pager{
		Page:      page,
		PageCount: pageCount,
		LastItem:  min(OffsetOfSize(page, size)+size, total),
		Total:     total,
		Pages:     pageLinks(ctx, param, page, pageCount),
	}
	if total > 0 {
		pager.FirstItem = OffsetOfSize(page, size) + 1
	}
	if page > 1 {
		pager.PreviousURL = pageURL(ctx, param, page-1)
	}
	if page < pageCount {
		pager.NextURL = pageURL(ctx, param, page+1)
	}

	return pager, true
}

func pageLinks(ctx fiber.Ctx, param string, current, count int64) (links []PageLink) {
	var previous int64
	for _, number := range []int64{1, current - 1, current, current + 1, count} {
		if number <= previous || number > count {
			continue
		}
		if number > previous+1 {
			links = append(links, PageLink{Gap: true})
		}
		links = append(links, PageLink{Number: number, URL: pageURL(ctx, param, number), Current: number == current})
		previous = number
	}

	return links
}

func pageURL(ctx fiber.Ctx, param string, page int64) string {
	query, _ := url.ParseQuery(string(ctx.Request().URI().QueryString()))
	query.Set(param, strconv.FormatInt(page, 10))

	return string(ctx.Request().URI().PathOriginal()) + "?" + query.Encode()
}

func ReturnPage(ctx fiber.Ctx, param string) (page int64, ok bool) {
	args := ctx.Request().URI().QueryArgs()
	if ctx.Method() == fiber.MethodPost {
		args = ctx.Request().PostArgs()
	}
	if !args.Has(param) {
		return 0, true
	}

	return parsePage(string(args.Peek(param)))
}
