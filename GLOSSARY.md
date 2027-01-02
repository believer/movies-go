# Movies

A personal movie diary: which movies were watched, when, with whom, and what they were rated.

## Language

**Movie intake**:
Bringing a movie into the diary from TMDB, or refreshing it, with its cast, crew, genres, languages, countries, production companies and awards.
_Avoid_: add movie, import, api

**Diary import**:
Bringing a user's Watches, Ratings and Reviews in from an IMDb ratings CSV or a Letterboxd export zip.
_Avoid_: using import for movie intake; call that movie intake

**Watch**:
A single viewing of a movie by a user on a date, possibly with friends and a location.
_Avoid_: seen, view

**Location**:
Where a user watched a movie, such as Home or a cinema. Each user keeps their own locations, and nobody else sees them.

**Approximate Watch**:
A Watch whose date is a stand-in, not the day it was seen: the day a diary import's movie was rated or reviewed, or one of the bulk-imported Watches before 2012. Stats that need the day, such as Watched by year and streaks, leave it out. Giving it a new date makes it exact.
_Avoid_: undated watch

**Friend**:
Someone a user watches movies with. Each user keeps their own friends, and nobody else sees them. A friend is a name, not an account.
_Avoid_: other user, seen with

**Linked friend**:
A friend linked to their own account. The user asks by username, in any case, and the request reaches only the account that had the username when asked: never one that takes it later. The link holds once that account accepts. It goes both ways: accepting gives the other user a linked friend too. Either side can unlink.

**Profile**:
What a user sees of a linked friend: how often and when they last watched together, and the friend's own latest watches and stats. Only while the link holds both ways.

**Suggested Watch**:
A watch a linked friend logged with the user, waiting in the user's inbox for them to add to their own diary or dismiss. It's hidden while the user has a watch of the same movie within 24 hours of it.
_Avoid_: notification, invite

**Inbox**:
Where a user's link requests and suggested watches wait for them.

**Rating**:
A user's score for a movie, from 1 to 10. A user can rate a movie again, and the latest rating is the one that counts.

**Review**:
A user's written opinion of a movie, public or private. One per user and movie.

**Series**:
An ordered group of movies, such as a franchise. A movie's number in a series belongs to the movie, not to any user. A series can sit under one or more **parent series**, such as a trilogy under its franchise, and a series page lists the movies of its **child series** too. A series is never its own ancestor.

**Now playing**:
A watch in progress: a movie a user has started but not finished, with a playback position.
_Avoid_: now watching, playback

**Watchlist**:
Movies a user intends to watch. A watch removes the movie from the watchlist.

**Own company**:
A production company that a person founded or owns, according to Wikidata. An actor in a movie their own company produced is in an **own production**.
_Avoid_: founder company, person company

**Official list**:
A published list of movies, such as IMDb's Top 250, usually ranked. It is the same for every user, who sees how many of its movies they have watched. Each one is a file in the repo, synced into the database.
_Avoid_: curated list, top list
