package handlers

import (
	"believer/movies/services/importer"
	"believer/movies/types"
	"bytes"
	"database/sql"
	"errors"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeImportService struct {
	latest        *importer.Job
	latestUser    string
	startCalled   bool
	startedUser   string
	startedSource importer.Source
	startedData   []byte
	startJob      importer.Job
	startErr      error
	stepUser      string
	stepJobID     int
	stepZone      *time.Location
	stepJob       importer.Job
	stepErr       error
}

func (f *fakeImportService) Latest(userID string) (*importer.Job, error) {
	f.latestUser = userID

	return f.latest, nil
}

func (f *fakeImportService) Start(userID string, source importer.Source, data []byte) (importer.Job, error) {
	f.startCalled = true
	f.startedUser = userID
	f.startedSource = source
	f.startedData = append([]byte(nil), data...)

	return f.startJob, f.startErr
}

func (f *fakeImportService) Step(userID string, jobID int, loc *time.Location) (importer.Job, error) {
	f.stepUser = userID
	f.stepJobID = jobID
	f.stepZone = loc

	return f.stepJob, f.stepErr
}

func (st settingsTest) upload(t *testing.T, source string, filename string, data []byte) (*http.Response, string) {
	t.Helper()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)

	if source != "" {
		require.NoError(t, w.WriteField("source", source))
	}

	if filename != "" {
		fw, err := w.CreateFormFile("file", filename)
		require.NoError(t, err)
		_, err = fw.Write(data)
		require.NoError(t, err)
	}

	require.NoError(t, w.Close())

	req := httptest.NewRequest(http.MethodPost, "/settings/import", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "token", Value: "active"})

	resp, err := st.app.Test(req)
	require.NoError(t, err)

	responseBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp, string(responseBody)
}

func TestSettingsImport(t *testing.T) {
	t.Run("starts an import and answers with its progress", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.imports.startJob = importer.Job{ID: 7, Source: importer.SourceIMDb, Total: 2}

		resp, body := st.upload(t, "imdb", "ratings.csv", []byte("the csv"))

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.True(t, st.imports.startCalled)
		assert.Equal(t, "user-123", st.imports.startedUser)
		assert.Equal(t, importer.SourceIMDb, st.imports.startedSource)
		assert.Equal(t, "the csv", string(st.imports.startedData))
		assert.Contains(t, body, `id="import-status"`)
		assert.Contains(t, body, `hx-post="/settings/import/7/step"`)
		assert.Contains(t, body, `hx-trigger="load"`)
		assert.Contains(t, body, "Importing 0 of 2")
	})

	tests := []struct {
		name     string
		source   string
		filename string
		startErr error
		status   int
		message  string
	}{
		{"missing file", "imdb", "", nil, http.StatusUnprocessableEntity, "Pick a file to import"},
		{"unknown source", "trakt", "ratings.csv", nil, http.StatusUnprocessableEntity, "Pick IMDb or Letterboxd"},
		{"missing source", "", "ratings.csv", nil, http.StatusUnprocessableEntity, "Pick IMDb or Letterboxd"},
		{"a running import", "imdb", "ratings.csv", importer.ErrImportRunning, http.StatusConflict, "An import is already running"},
		{"no watches", "imdb", "ratings.csv", importer.ErrNoWatches, http.StatusUnprocessableEntity, "No movies found in that file"},
		{"an invalid export", "imdb", "ratings.csv", importer.InvalidExportError{Reason: "That isn't an IMDb ratings export"}, http.StatusUnprocessableEntity, "That isn't an IMDb ratings export"},
	}

	for _, tc := range tests {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			st := setupSettingsApp(t)
			st.imports.startErr = tc.startErr

			resp, body := st.upload(t, tc.source, tc.filename, []byte("data"))

			assert.Equal(t, tc.status, resp.StatusCode)
			assert.Equal(t, "#import-error", resp.Header.Get("HX-Retarget"))
			assert.Equal(t, tc.message, html.UnescapeString(body))

			if (tc.source != "imdb" && tc.source != "letterboxd") || tc.filename == "" {
				assert.False(t, st.imports.startCalled)
			}
		})
	}
}

func TestSettingsImportStep(t *testing.T) {
	t.Run("answers with the summary of the last watch", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.imports.stepJob = importer.Job{
			ID: 7, Source: importer.SourceIMDb, Total: 1, Processed: 1, Imported: 1, Finished: true,
		}

		resp, body := st.request(t, http.MethodPost, "/settings/import/7/step", nil)

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "user-123", st.imports.stepUser)
		assert.Equal(t, 7, st.imports.stepJobID)
		assert.Equal(t, "Asia/Tokyo", st.imports.stepZone.String())
		assert.Contains(t, body, "1 watch imported, 0 already existed, 0 not found.")
		assert.NotContains(t, body, `hx-post="/settings/import/7/step"`)
	})

	t.Run("answers 404 for another user's or unknown import", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.imports.stepErr = sql.ErrNoRows

		resp, _ := st.request(t, http.MethodPost, "/settings/import/7/step", nil)

		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("says the import stopped when a step fails", func(t *testing.T) {
		st := setupSettingsApp(t)
		st.imports.stepErr = errors.New("connection lost")

		resp, body := st.request(t, http.MethodPost, "/settings/import/7/step", nil)

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
		assert.Contains(t, body, `id="import-status"`)
		assert.Contains(t, body, "The import stopped. Reload the page to continue it.")
		assert.NotContains(t, body, `hx-post="/settings/import/7/step"`)
	})
}

func TestSettingsShowsLatestImport(t *testing.T) {
	st := setupSettingsApp(t)
	st.repo.On("GetWatchProviders", "user-123").Return("", nil)
	st.admins.On("IsAdmin", "user-123").Return(false, nil)
	st.friends.On("GetFriends", "user-123").Return([]types.Friend{}, nil)
	st.locations.On("GetLocations", "user-123").Return([]types.Location{}, nil)
	st.imports.latest = &importer.Job{ID: 9, Total: 3, Processed: 1}

	resp, body := st.request(t, http.MethodGet, "/settings", nil)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "user-123", st.imports.latestUser)
	assert.Contains(t, body, `hx-post="/settings/import/9/step"`)
	assert.Contains(t, body, "Importing 1 of 3")
	assert.Contains(t, body, "A Letterboxd export .zip, or an IMDb ratings.csv")
}
