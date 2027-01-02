package handlers

import (
	"believer/movies/db"
	"believer/movies/slug"
	"believer/movies/timezone"
	"cmp"
	"math"
	"mime"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

type Request struct {
	*fiber.Ctx
}

func NewRequest(c *fiber.Ctx) Request {
	return Request{c}
}

// UserID returns the authenticated user's ID or an empty string.
func (r Request) UserID() string {
	s, _ := r.Locals("UserId").(string)
	return s
}

// IsAuthenticated returns true if the user is authenticated, otherwise false.
func (r Request) IsAuthenticated() bool {
	b, _ := r.Locals("IsAuthenticated").(bool)
	return b
}

// TimeZone returns the viewer's time zone, which pages show times in.
func (r Request) TimeZone() *time.Location {
	return timezone.FromContext(r.Context())
}

// FormTimeZone returns the time zone a form's times are in: the one its
// time_zone field names, which it was filled in, or the viewer's.
func (r Request) FormTimeZone() *time.Location {
	if name := r.FormValue("time_zone"); name != "" {
		return timezone.Parse(name)
	}

	return r.TimeZone()
}

// ParamID returns the ID in the path parameter key, alone or after the last
// hyphen of a self-healing URL. An ID is a positive 32-bit integer, the
// range of the ID columns. Anything else is no row's ID, so it returns
// fiber.ErrNotFound: a page answers it with NotFound(c), and a fragment
// returns it, which answers a plain 404 like any missing row.
func (r Request) ParamID(key string) (int, error) {
	return positiveInt32(slug.ID(r.Params(key)))
}

// ParamIDString returns ParamID formatted as a decimal string.
func (r Request) ParamIDString(key string) (string, error) {
	id, err := r.ParamID(key)
	if err != nil {
		return "", err
	}

	return strconv.Itoa(id), nil
}

// ParamNumber returns the path parameter key as a positive 32-bit integer,
// such as a year. Unlike ParamID it reads the whole value, since a number
// has no self-healing URL. Anything else returns fiber.ErrNotFound, as for
// ParamID.
func (r Request) ParamNumber(key string) (int, error) {
	return positiveInt32(r.Params(key))
}

// ParamNumberString returns ParamNumber formatted as a decimal string.
func (r Request) ParamNumberString(key string) (string, error) {
	n, err := r.ParamNumber(key)
	if err != nil {
		return "", err
	}

	return strconv.Itoa(n), nil
}

func positiveInt32(s string) (int, error) {
	n, err := strconv.ParseInt(s, 10, 32)

	if err != nil || n < 1 {
		return 0, fiber.ErrNotFound
	}

	return int(n), nil
}

// IDString returns the self-healed ID from path as a string.
func (r Request) IDString() string {
	return slug.ID(r.Params("id"))
}

// Year returns the "year" query parameter, defaulting to "All".
func (r Request) Year() string {
	return r.QueryDefault("year", "All")
}

// pageSize matches the LIMIT 50 in the paged queries in db/
const pageSize = 50

// maxPage is the last page whose offset fits in 32 bits, so Offset can't
// overflow
const maxPage = math.MaxInt32 / pageSize

// Page returns the "page" query parameter, defaulting to 1. A page below 1
// is page 1, and one past maxPage is maxPage, so Offset never goes negative.
func (r Request) Page() int {
	return min(max(r.QueryInt("page", 1), 1), maxPage)
}

// Offset returns the SQL query offset based on the current page.
func (r Request) Offset() int {
	return (r.Page() - 1) * pageSize
}

// Years returns the years a year picker offers the user, from this year
// back to their first exact Watch's.
func (r Request) Years(repo db.WatchYearsQuerier) ([]string, error) {
	first, err := repo.FirstWatchYear(r.UserID())

	if err != nil {
		return nil, err
	}

	return AvailableYears(time.Now(), first), nil
}

// YearsWithAll returns Years with "All" first, for a picker that can show
// every year at once.
func (r Request) YearsWithAll(repo db.WatchYearsQuerier) ([]string, error) {
	years, err := r.Years(repo)

	if err != nil {
		return nil, err
	}

	return append([]string{"All"}, years...), nil
}

// QueryDefault returns a query parameter, falling back to defaultValue if empty.
func (r Request) QueryDefault(key, defaultValue string) string {
	return cmp.Or(r.Query(key), defaultValue)
}

// Accepts reports whether mediaType is one of the media types in Accept,
// with or without parameters. A wildcard like */* doesn't count, so a
// browser still gets HTML.
func (r Request) Accepts(mediaType string) bool {
	for accepted := range strings.SplitSeq(r.Get("Accept"), ",") {
		parsed, _, err := mime.ParseMediaType(accepted)

		if err == nil && parsed == mediaType {
			return true
		}
	}

	return false
}

// IsHTMX reports whether the request was made by htmx.
func (r Request) IsHTMX() bool {
	return r.Get("HX-Request") == "true"
}

// ClientIP is the IP Fly's proxy names in Fly-Client-IP. It relies on the app
// running behind that proxy, which sets the header from the connection it
// accepted, so a client can't pick it. Anywhere else a client could set the
// header and pick its own IP. The proxy connects from an address of its own,
// which c.IP() would give for every client. Without the header, as in
// development, it's the connection's IP.
func (r Request) ClientIP() string {
	if ip := r.Get("Fly-Client-IP"); ip != "" {
		return ip
	}

	return r.IP()
}
