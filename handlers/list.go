package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"
	"slices"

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
		return err
	}

	return Render(c, views.OfficialLists(views.OfficialListsProps{
		Lists: listData,
	}))
}

func (h *ListHandler) GetListById(c *fiber.Ctx) error {
	req := NewRequest(c)
	id, err := req.ParamIDString("id")
	if err != nil {
		return NotFound(c)
	}

	sort := req.QueryDefault("sort", "seen")
	l, err := h.repo.GetList(id)
	if err != nil {
		return pageError(c, err)
	}

	movies, err := h.repo.GetListMovies(id, req.UserID())

	if err != nil {
		return err
	}

	seen := movies.Seen()

	// An unranked list's movies have no rank
	ranked := slices.ContainsFunc(movies, func(m types.Movie) bool { return m.Rank != 0 })

	return Render(c, views.ListPage(views.ListPageProps{
		Description: l.Description,
		Title:       l.Name,
		Subtitle:    l.Source,
		Movies:      movies,
		Slug:        l.Href(),
		Sort:        views.ToListSort(sort, ranked),
		Ranked:      ranked,
		Seen:        seen,
		Unseen:      len(movies) - seen,
	}))
}

func (h *ListHandler) GetListsByMovieId(c *fiber.Ctx) error {
	id, err := NewRequest(c).ParamIDString("id")
	if err != nil {
		return err
	}

	lists, err := h.repo.GetListsByMovieID(id)

	if err != nil {
		return err
	}

	return Render(c, views.MovieLists(views.MovieListsProps{
		Lists: lists,
	}))
}
