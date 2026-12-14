package types

import (
	"believer/movies/format"
	"believer/movies/slug"
)

type List struct {
	Description string  `db:"description"`
	ID          string  `db:"id"`
	Name        string  `db:"name"`
	Rank        int     `db:"rank"`
	Slug        string  `db:"slug"`
	Source      string  `db:"source"`
	PercentSeen float64 `db:"percent_seen"`
	SeenMovies  int     `db:"seen_movies"`
	TotalMovies int     `db:"total_movies"`
}

func (l List) Title() string {
	return l.Name
}

func (l List) Href() string {
	return slug.URL("list", l.Slug, l.ID)
}

type ListItem struct {
	Name     string `db:"name" json:"name"`
	LinkName string `db:"link_name" json:"linkName"`
	ID       string `db:"id" json:"id"`
	Count    int    `db:"count" json:"count"`
}

func (l ListItem) LinkTo(root string) string {
	if l.LinkName != "" {
		return slug.URL(root, l.LinkName, l.ID)
	}

	return slug.URL(root, l.Name, l.ID)
}

func (l ListItem) FormattedCount() string {
	return format.Number(l.Count)
}
