package types

import (
	"believer/movies/slug"
	"strconv"
	"time"
)

func movieLink(title string, id int) string {
	return slug.URL("movie", title, strconv.Itoa(id))
}

func personLink(name string, id int) string {
	return slug.URL("person", name, strconv.Itoa(id))
}

func seriesLink(name string, id int) string {
	return slug.URL("series", name, strconv.Itoa(id))
}

func friendLink(name string, id int) string {
	return slug.URL("friend", name, strconv.Itoa(id))
}

func yearLink(t time.Time) string {
	return "/year/" + t.Format("2006")
}
