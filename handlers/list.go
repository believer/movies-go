package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"
	"database/sql"
	"errors"
	"slices"
	"strconv"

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
	paramID, err := req.ParamID("id")

	if err != nil {
		return NotFound(c)
	}

	id := strconv.Itoa(paramID)
	sort := req.QueryDefault("sort", "seen")
	l, err := h.repo.GetList(id)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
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
	req := NewRequest(c)
	movieID, err := req.ParamID("id")

	if err != nil {
		return err
	}

	lists, err := h.repo.GetListsByMovieID(strconv.Itoa(movieID))

	if err != nil {
		return err
	}

	return Render(c, views.MovieLists(views.MovieListsProps{
		Lists: lists,
	}))
}
