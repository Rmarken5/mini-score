package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/labstack/echo/v4"
)

const (
	contentTypeTextPlain = "text/plain; charset=utf-8"
	contentTypeJSON      = "application/json; charset=utf-8"

	cacheControlIndex     = "public, max-age=3600"
	cacheControlImmutable = "public, max-age=86400"
	cacheControlShort     = "public, max-age=5, stale-while-revalidate=25"
)

var easternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

// writeCachedResponse writes body with cache validators and handles
// conditional GET requests. Responses with a matching If-None-Match header
// return 304 Not Modified with no body.
func writeCachedResponse(c echo.Context, contentType string, body []byte, cacheControl, etagVariant string) error {
	header := c.Response().Header()
	etag := computeETag(etagVariant, body)
	header.Set("ETag", etag)
	header.Set("Cache-Control", cacheControl)
	addVary(header, "Accept-Encoding", "User-Agent")

	if ifNoneMatchMatches(c.Request().Header.Values("If-None-Match"), etag) {
		return c.NoContent(http.StatusNotModified)
	}

	return c.Blob(http.StatusOK, contentType, body)
}

func computeETag(variant string, body []byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte(variant))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(body)
	sum := h.Sum(nil)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func ifNoneMatchMatches(values []string, etag string) bool {
	target := normalizeETag(etag)
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			candidate := strings.TrimSpace(part)
			if candidate == "" {
				continue
			}
			if candidate == "*" {
				return true
			}
			if normalizeETag(candidate) == target {
				return true
			}
		}
	}
	return false
}

func normalizeETag(tag string) string {
	tag = strings.TrimSpace(tag)
	if strings.HasPrefix(tag, "W/") {
		tag = strings.TrimSpace(strings.TrimPrefix(tag, "W/"))
	}
	return tag
}

// addVary merges values into the Vary header without duplicating tokens.
func addVary(header http.Header, values ...string) {
	var tokens []string
	addToken := func(token string) {
		token = strings.TrimSpace(token)
		if token == "" {
			return
		}
		for _, existing := range tokens {
			if strings.EqualFold(existing, token) {
				return
			}
		}
		tokens = append(tokens, token)
	}

	for _, value := range header.Values(echo.HeaderVary) {
		for _, part := range strings.Split(value, ",") {
			addToken(part)
		}
	}
	for _, value := range values {
		addToken(value)
	}
	if len(tokens) > 0 {
		header.Set(echo.HeaderVary, strings.Join(tokens, ", "))
	}
}

func cacheControlFor(immutable bool) string {
	if immutable {
		return cacheControlImmutable
	}
	return cacheControlShort
}

// dayResponseCacheControl returns a long-lived cache policy once the requested
// Eastern calendar day has ended. dayEnd is the following midnight in Eastern
// time, not UTC midnight: evening games on the requested day are still live
// after UTC midnight and must keep the short cache policy.
func dayResponseCacheControl(date time.Time, dateSpecified bool, now time.Time) string {
	if !dateSpecified {
		return cacheControlShort
	}
	year, month, day := date.Date()
	dayEnd := time.Date(year, month, day+1, 0, 0, 0, 0, easternLocation)
	return cacheControlFor(!now.Before(dayEnd))
}

// mlbResponseCacheControl returns a long-lived cache policy once the requested
// calendar day has ended.
func mlbResponseCacheControl(date time.Time, dateSpecified bool, now time.Time) string {
	return dayResponseCacheControl(date, dateSpecified, now)
}

// nflResponseCacheControl returns a long-lived cache policy once the
// Tuesday-Monday week containing date has ended.
func nflResponseCacheControl(date time.Time, dateSpecified bool, now time.Time) string {
	if !dateSpecified {
		return cacheControlShort
	}
	return cacheControlFor(!now.Before(nflWeekEnd(date)))
}

// nflWeekEnd mirrors general.EndTime: the coming Monday at 23:59:59 in the
// Eastern timezone, returned in UTC.
func nflWeekEnd(date time.Time) time.Time {
	daysToAdd := int(time.Monday - date.Weekday())
	if daysToAdd < 0 {
		daysToAdd += 7
	}
	comingMonday := date.AddDate(0, 0, daysToAdd)
	end := time.Date(comingMonday.Year(), comingMonday.Month(), comingMonday.Day(), 23, 59, 59, 0, easternLocation)
	return end.UTC()
}
