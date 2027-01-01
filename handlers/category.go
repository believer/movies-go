package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

func renderCategoryList[T views.RootViewItem](
	c *fiber.Ctx,
	fetch func() ([]T, error),
	title, emptyState string,
) error {
	items, err := fetch()
	if err != nil {
		return err
	}

	return Render(c, views.RootView(views.RootViewProps{
		EmptyState: emptyState,
		Title:      title,
		Items:      views.ToViewItems(items),
	}))
}

func renderCategoryStats(
	c *fiber.Ctx,
	repo db.WatchYearsQuerier,
	fetch func(userID, year string) ([]types.ListItem, error),
	root, title string,
) error {
	req := NewRequest(c)
	items, err := fetch(req.UserID(), req.Year())
	if err != nil {
		return err
	}

	years, err := req.YearsWithAll(repo)
	if err != nil {
		return err
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  items,
		Href:  "/" + root,
		Route: "/" + root + "/stats",
		Root:  root,
		Title: title,
		Year:  req.Year(),
		Years: years,
	}))
}

func loadCategoryMovies(
	c *fiber.Ctx,
	id string,
	getName func(string) (string, error),
	getMovies func(string, string, int) (types.Movies, error),
	root, emptyState string,
) (views.ListViewProps, bool, error) {
	req := NewRequest(c)
	name, err := getName(id)
	if errors.Is(err, sql.ErrNoRows) {
		return views.ListViewProps{}, false, NotFound(c)
	}
	if err != nil {
		return views.ListViewProps{}, false, err
	}

	movies, err := getMovies(id, req.UserID(), req.Offset())
	if err != nil {
		return views.ListViewProps{}, false, err
	}

	return views.ListViewProps{
		EmptyState: emptyState,
		Name:       name,
		NextPage:   nextPage(req, "/"+root+"/"+id, len(movies)),
		Movies:     movies,
	}, true, nil
}

func renderCategoryMovies(
	c *fiber.Ctx,
	id string,
	getName func(string) (string, error),
	getMovies func(string, string, int) (types.Movies, error),
	root, emptyState string,
) error {
	props, ok, err := loadCategoryMovies(c, id, getName, getMovies, root, emptyState)
	if err != nil || !ok {
		return err
	}

	return renderPage(c, len(props.Movies), views.ListView(props))
}

func renderNumericCategoryMovies(
	c *fiber.Ctx,
	getName func(string) (string, error),
	getMovies func(string, string, int) (types.Movies, error),
	root, emptyState string,
) error {
	paramID, err := NewRequest(c).ParamID("id")
	if err != nil {
		return NotFound(c)
	}

	return renderCategoryMovies(c, strconv.Itoa(paramID), getName, getMovies, root, emptyState)
}
