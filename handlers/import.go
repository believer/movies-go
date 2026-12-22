package handlers

import (
	"believer/movies/services/importer"
	"believer/movies/views"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
)

// ImportService runs a user's diary imports.
type ImportService interface {
	Start(userID string, source importer.Source, data []byte) (importer.Job, error)
	Step(userID string, jobID int, loc *time.Location) (importer.Job, error)
	Latest(userID string) (*importer.Job, error)
}

// Import starts an import from an uploaded IMDb or Letterboxd export.
func (h *SettingsHandler) Import(c *fiber.Ctx) error {
	const target = "#import-error"

	userID := NewRequest(c).UserID()

	source, err := importer.ParseSource(c.FormValue("source"))

	if errors.Is(err, importer.ErrUnknownSource) {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Pick IMDb or Letterboxd")
	}

	if err != nil {
		return err
	}

	fileHeader, err := c.FormFile("file")

	if err != nil || fileHeader == nil {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Pick a file to import")
	}

	file, err := fileHeader.Open()

	if err != nil {
		return formError(c, fiber.StatusUnprocessableEntity, target, "We couldn't read that file")
	}

	data, err := io.ReadAll(io.LimitReader(file, importer.MaxExportBytes+1))
	_ = file.Close()

	if err != nil {
		return formError(c, fiber.StatusUnprocessableEntity, target, "We couldn't read that file")
	}

	if len(data) > importer.MaxExportBytes {
		return formError(c, fiber.StatusUnprocessableEntity, target, fmt.Sprintf("That file is too large. The limit is %d MB", importer.MaxExportBytes>>20))
	}

	job, err := h.imports.Start(userID, source, data)

	var invalid importer.InvalidExportError

	switch {
	case errors.Is(err, importer.ErrImportRunning):
		return formError(c, fiber.StatusConflict, target, "An import is already running")
	case errors.Is(err, importer.ErrNoWatches):
		return formError(c, fiber.StatusUnprocessableEntity, target, "No movies found in that file")
	case errors.As(err, &invalid):
		return formError(c, fiber.StatusUnprocessableEntity, target, invalid.Reason)
	case err != nil:
		return err
	}

	return Render(c, views.SettingsImportStatus(job))
}

// ImportStep logs the next Watch of an import and answers with its progress.
func (h *SettingsHandler) ImportStep(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()

	jobID, err := req.ParamID("id")

	if err != nil {
		return err
	}

	job, err := h.imports.Step(userID, jobID, req.TimeZone())

	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}

	// htmx swaps an error response in too, so the status says the import
	// stopped instead of the page's error
	if err != nil {
		slog.Error("Import step failed", "job", jobID, "error", err)
		c.Status(fiber.StatusInternalServerError)

		return Render(c, views.SettingsImportStopped())
	}

	InvalidateStatsCache(userID)

	return Render(c, views.SettingsImportStatus(job))
}
