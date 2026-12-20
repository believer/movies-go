package main

import (
	"believer/movies/components/layout"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Every CSS file on disk ends up in the stylesheet, so a narrower embed
// pattern can't silently drop one
func TestEmbeddedStylesheet(t *testing.T) {
	stylesheet, err := layout.BuildStylesheet(css)

	assert.NoError(t, err)

	for _, dir := range []string{"styles", "components", "views"} {
		err := fs.WalkDir(os.DirFS("."), dir, func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || path.Ext(name) != ".css" {
				return err
			}

			assert.Contains(t, string(stylesheet), "/* "+name+" */")

			return nil
		})

		assert.NoError(t, err)
	}
}

var (
	cssComment     = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssDeclaration = regexp.MustCompile(`([a-z-]+)\s*:\s*([^;{}]+);`)
	cssDuration    = regexp.MustCompile(`(^|[\s,(])\d*\.?\d+m?s\b`)
	cssLength      = regexp.MustCompile(`(^|[\s,(])\d*\.?\d+px\b`)
	cssColor       = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|oklch|oklab|lch|lab)\(\s*[\d.]`)
)

// Radii, durations, font weights and colors come from styles/tokens.css, so components
// can't drift apart by a pixel or a few milliseconds
func TestStylesheetUsesTokens(t *testing.T) {
	err := fs.WalkDir(css, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(name) != ".css" || name == "styles/tokens.css" {
			return err
		}

		source, err := fs.ReadFile(css, name)

		if err != nil {
			return err
		}

		for _, m := range cssDeclaration.FindAllStringSubmatch(cssComment.ReplaceAllString(string(source), ""), -1) {
			property, value := m[1], strings.TrimSpace(m[2])

			switch {
			case strings.HasSuffix(property, "radius"):
				assert.False(t, strings.Contains(value, "--spacing-") || cssLength.MatchString(value),
					"%s: %s: %s, use a --rounded-* token", name, property, value)
			case strings.HasPrefix(property, "transition") || strings.HasPrefix(property, "animation"):
				assert.False(t, cssDuration.MatchString(value),
					"%s: %s: %s, use a --duration-* token", name, property, value)
			case property == "font-weight":
				assert.True(t, value == "inherit" || strings.HasPrefix(value, "var(--font-"),
					"%s: %s: %s, use a --font-* token", name, property, value)
			}

			assert.False(t, cssColor.MatchString(value),
				"%s: %s: %s, use a color token", name, property, value)
		}

		return nil
	})

	assert.NoError(t, err)
}
