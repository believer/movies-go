package handlers

import (
	"believer/movies/db"
	"believer/movies/slug"
	"believer/movies/views"

	"github.com/gofiber/fiber/v2"
)

type ListHandler struct {
	repo db.ListQuerier
}

func NewListHandler(repo db.ListQuerier) *ListHandler {
	return &ListHandler{repo}
}

func (h *ListHandler) GetLists(c *fiber.Ctx) error {
	req := NewRequest(c)
	listData, err := h.repo.GetLists(req.UserID())

	if err != nil {
		return Render(c, views.NotFound())
	}

	return Render(c, views.RootView(views.RootViewProps{
		EmptyState: "No lists",
		Title:      "Official lists",
		Items:      views.ToViewItems(listData),
	}))
}

func (h *ListHandler) GetListById(c *fiber.Ctx) error {
	req := NewRequest(c)
	id := req.IDString()
	sort := req.QueryDefault("sort", "seen")
	l, err := h.repo.GetList(id)

	if err != nil {
		return Render(c, views.NotFound())
	}

	movies, err := h.repo.GetListMovies(id, req.UserID())

	if err != nil {
		return Render(c, views.NotFound())
	}

	seen := 0
	ranked := false
	for _, m := range movies {
		if m.Seen {
			seen += 1
		}

		// An unranked list's movies have no rank
		ranked = ranked || m.Rank != 0
	}

	return Render(c, views.ListPage(views.ListPageProps{
		Description: l.Description,
		Title:       l.Name,
		Subtitle:    l.Source,
		Movies:      movies,
		Slug:        slug.URL("list", l.Slug, l.ID),
		Sort:        views.ToListSort(sort, ranked),
		Ranked:      ranked,
		Seen:        seen,
		Unseen:      len(movies) - seen,
	}))
}

func (h *ListHandler) GetListsByMovieId(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID := req.IDString()

	lists, err := h.repo.GetListsByMovieID(movieID)

	if err != nil {
		return err
	}

	return Render(c, views.MovieLists(views.MovieListsProps{
		Lists: lists,
	}))
}
