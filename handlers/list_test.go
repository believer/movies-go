package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/types"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	rankedMovies = types.Movies{
		{ID: 1, Title: "Heat", Rank: 1},
		{ID: 2, Title: "Alien", Rank: 1, Seen: true},
		{ID: 3, Title: "Vertigo", Rank: 3},
	}
	unrankedMovies = types.Movies{
		{ID: 1, Title: "Heat"},
		{ID: 2, Title: "Alien", Seen: true},
		{ID: 3, Title: "Vertigo"},
	}
)

func getListPage(t *testing.T, url string, list types.List, movies types.Movies) *goquery.Document {
	t.Helper()

	repo := mocks.NewMockListQuerier(t)
	repo.On("GetList", "1").Return(list, nil).Maybe()
	repo.On("GetListMovies", "1", "user-123").Return(movies, nil).Maybe()
	repo.On("GetListsByMovieID", "1").Return([]types.List{
		{ID: "1", Name: "Ranked", Slug: "ranked", Rank: 2},
		{ID: "2", Name: "Unranked", Slug: "unranked"},
	}, nil).Maybe()

	h := NewListHandler(repo)
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		return c.Next()
	})
	app.Get("/list/:id", h.GetListById)
	app.Get("/movie/:id/lists", h.GetListsByMovieId)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, url, nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	require.NoError(t, err)

	return doc
}

// rows returns each movie row's title and the number it shows, "" for none
func rows(doc *goquery.Document) []string {
	var out []string

	doc.Find("li").Each(func(_ int, li *goquery.Selection) {
		title := strings.TrimSpace(li.Find("a").First().Text())

		if title == "" {
			return
		}

		number, ok := li.Attr("data-number")

		switch {
		case !li.HasClass("numbered"):
			number = ""
		case !ok:
			// A numbered row without a number shows a counter or an empty
			// number column
			number = "numbered"
		}

		out = append(out, number+" "+title)
	})

	return out
}

func sortOptions(doc *goquery.Document) []string {
	var out []string

	doc.Find(`select[name="sort"] option`).Each(func(_ int, o *goquery.Selection) {
		out = append(out, strings.TrimSpace(o.Text()))
	})

	return out
}

func TestGetListById(t *testing.T) {
	ranked := types.List{ID: "1", Name: "Ranked", Slug: "ranked"}

	t.Run("numbers a ranked list's movies by rank, ties included", func(t *testing.T) {
		doc := getListPage(t, "/list/ranked-1?sort=Rank", ranked, rankedMovies)

		assert.Equal(t, []string{"1 Heat", "1 Alien", "3 Vertigo"}, rows(doc))
		assert.Equal(t, []string{"Seen", "Rank"}, sortOptions(doc))
	})

	t.Run("numbers a ranked list's unseen and seen movies by rank", func(t *testing.T) {
		doc := getListPage(t, "/list/ranked-1", ranked, rankedMovies)

		assert.Equal(t, []string{"1 Heat", "3 Vertigo", "1 Alien"}, rows(doc))
	})

	t.Run("shows an unranked list's movies without numbers, sorted by year", func(t *testing.T) {
		doc := getListPage(t, "/list/ranked-1?sort=Year", ranked, unrankedMovies)

		assert.Equal(t, []string{" Heat", " Alien", " Vertigo"}, rows(doc))
		assert.Equal(t, []string{"Seen", "Year"}, sortOptions(doc))
	})

	t.Run("shows an unranked list's unseen and seen movies without numbers", func(t *testing.T) {
		doc := getListPage(t, "/list/ranked-1", ranked, unrankedMovies)

		assert.Equal(t, []string{" Heat", " Vertigo", " Alien"}, rows(doc))
	})

	t.Run("shows how much of a large list is seen with thousands separators", func(t *testing.T) {
		movies := make(types.Movies, 1234)

		for i := range movies {
			movies[i] = types.Movie{ID: i + 1, Title: "Heat", Seen: i < 1000}
		}

		doc := getListPage(t, "/list/ranked-1", ranked, movies)

		assert.Equal(t, "81% (1,000 / 1,234)", strings.TrimSpace(doc.Find(".position > div").Last().Text()))
	})
}

func TestGetLists(t *testing.T) {
	repo := mocks.NewMockListQuerier(t)
	repo.On("GetLists", "user-123").Return([]types.List{
		{ID: "1", Name: "The 1,000 Greatest Films", Slug: "tspdt", SeenMovies: 1000, TotalMovies: 1234},
	}, nil)

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		return c.Next()
	})
	app.Get("/list", NewListHandler(repo).GetLists)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/list", nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, "1,000/1,234", strings.TrimSpace(doc.Find(".official-lists__count").Text()))
}

func TestGetListsByMovieId(t *testing.T) {
	doc := getListPage(t, "/movie/heat-1/lists", types.List{}, nil)

	var got []string
	doc.Find("li").Each(func(_ int, li *goquery.Selection) {
		got = append(got, strings.Join(strings.Fields(li.Text()), " "))
	})

	assert.Equal(t, []string{"Ranked #2", "Unranked"}, got)
}

// A failing query is an error, not a missing list
func TestListPagesFailWithTheQuery(t *testing.T) {
	repo := mocks.NewMockListQuerier(t)
	repo.On("GetLists", "user-123").Return(nil, sql.ErrConnDone)
	repo.On("GetList", "1").Return(types.List{}, sql.ErrConnDone)

	h := NewListHandler(repo)
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		return c.Next()
	})
	app.Get("/list", h.GetLists)
	app.Get("/list/:id", h.GetListById)

	for _, path := range []string{"/list", "/list/ranked-1"} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode, path)
	}
}
