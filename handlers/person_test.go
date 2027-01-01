package handlers

import (
	"believer/movies/db/mocks"
	"believer/movies/types"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type personHandlerTest struct {
	name         string
	url          string
	mockSetup    func(*mocks.MockPersonQuerier)
	mockAssert   func(*mocks.MockPersonQuerier)
	expectedCode int
}

func setupPersonApp(h *PersonHandler) *fiber.App {
	app := fiber.New()

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("UserId", "user-123")
		c.Locals("IsAuthenticated", c.Cookies("token") != "")
		return c.Next()
	})

	app.Get("/person/:id", h.GetPersonByID)

	return app
}

func runPersonHandlerTests(t *testing.T, tests []personHandlerTest) {
	t.Helper()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockPersonQuerier(t)
			tt.mockSetup(repo)

			app := setupPersonApp(NewPersonHandler(repo))
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			resp, err := app.Test(req)

			assert.NoError(t, err)
			assert.Equal(t, tt.expectedCode, resp.StatusCode)

			if tt.mockAssert != nil {
				tt.mockAssert(repo)
			}

			repo.AssertExpectations(t)
		})
	}
}

func TestGetPersonByID(t *testing.T) {
	person := types.Person{Name: "Brad Pitt"}
	awards := types.Awards{
		{Category: "Best Actor", Type: "academy-award"},
		{Category: "Best Supporting Actor", Type: "bafta"},
	}

	runPersonHandlerTests(t, []personHandlerTest{
		{
			name: "returns person and awards",
			url:  "/person/brad-pitt-1",
			mockSetup: func(m *mocks.MockPersonQuerier) {
				m.On("GetPersonByID", "1", "user-123").Return(person, nil)
				m.On("GetAwards", "1").Return(awards, nil)
				m.On("GetOwnCompanies", "1", "user-123").Return([]types.OwnCompany{{ID: 1, Name: "Plan B Entertainment", Ownership: types.Ownership{Founded: true}}}, nil)
			},
			expectedCode: http.StatusOK,
		},
		{
			name: "handles missing person",
			url:  "/person/brad-pitt-1",
			mockSetup: func(m *mocks.MockPersonQuerier) {
				m.On("GetPersonByID", "1", "user-123").Return(person, sql.ErrNoRows)
			},
			mockAssert: func(m *mocks.MockPersonQuerier) {
				m.AssertNotCalled(t, "GetAwards", "1")
			},
			expectedCode: http.StatusNotFound,
		},
		{
			name: "handles awards error",
			url:  "/person/brad-pitt-1",
			mockSetup: func(m *mocks.MockPersonQuerier) {
				m.On("GetPersonByID", "1", "user-123").Return(person, nil)
				m.On("GetAwards", "1").Return(nil, fmt.Errorf("Test"))
			},
			mockAssert: func(m *mocks.MockPersonQuerier) {
				m.AssertNotCalled(t, "GetOwnCompanies", "1", "user-123")
			},
			expectedCode: http.StatusInternalServerError,
		},
		{
			name: "handles own companies error",
			url:  "/person/brad-pitt-1",
			mockSetup: func(m *mocks.MockPersonQuerier) {
				m.On("GetPersonByID", "1", "user-123").Return(person, nil)
				m.On("GetAwards", "1").Return(awards, nil)
				m.On("GetOwnCompanies", "1", "user-123").Return(nil, fmt.Errorf("Test"))
			},
			expectedCode: http.StatusInternalServerError,
		},
	})
}

func TestGetPersonByIDAddWatchLink(t *testing.T) {
	repo := mocks.NewMockPersonQuerier(t)
	person := types.Person{
		ID:   1,
		Name: "Michael Mann",
		Director: types.PersonMovies{
			{ID: 456, ImdbID: "tt0113277", Title: "Heat"},
		},
	}

	repo.On("GetPersonByID", "1", "user-123").Return(person, nil)
	repo.On("GetAwards", "1").Return(types.Awards{}, nil)
	repo.On("GetOwnCompanies", "1", "user-123").Return([]types.OwnCompany{}, nil)

	app := setupPersonApp(NewPersonHandler(repo))
	req := httptest.NewRequest(http.MethodGet, "/person/michael-mann-1", nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "active"})
	resp, err := app.Test(req)

	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	require.NoError(t, err)

	link := doc.Find(`a[title="Add watch"]`)
	require.Equal(t, 1, link.Length())
	assert.Equal(t, "/movie/new?imdbId=tt0113277&id=456", link.AttrOr("href", ""))
}
