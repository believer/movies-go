package types

import (
	"believer/movies/slug"
	"strconv"
	"time"
)

func idLink(root, name string, id int) string {
	return slug.URL(root, name, strconv.Itoa(id))
}

func movieLink(title string, id int) string   { return idLink("movie", title, id) }
func personLink(name string, id int) string   { return idLink("person", name, id) }
func seriesLink(name string, id int) string   { return idLink("series", name, id) }
func friendLink(name string, id int) string   { return idLink("friend", name, id) }
func locationLink(name string, id int) string { return idLink("location", name, id) }

func yearLink(t time.Time) string {
	return "/year/" + t.Format("2006")
}
