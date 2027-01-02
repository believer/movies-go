package format

import (
	"log/slog"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

const (
	Credits     = "%d credit"
	Days        = "%d day"
	Movies      = "%d movie"
	Nominations = "%d nomination"
	Users       = "%d user"
	Watches     = "%d watch"
	Wins        = "%d win"
)

func init() {
	for _, entry := range [][2]string{
		{Credits, "%d credits"},
		{Days, "%d days"},
		{Movies, "%d movies"},
		{Nominations, "%d nominations"},
		{Users, "%d users"},
		{Watches, "%d watches"},
		{Wins, "%d wins"},
	} {
		msg := plural.Selectf(1, "%d", plural.One, entry[0], plural.Other, entry[1])
		if err := message.Set(language.English, entry[0], msg); err != nil {
			slog.Error("Could not register plural message", "key", entry[0], "error", err)
		}
	}
}

// Plural formats a plural message with the given count and key.
func Plural(key string, count int) string {
	return message.NewPrinter(language.English).Sprintf(key, count)
}
