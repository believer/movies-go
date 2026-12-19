package db

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListProductionCompanies(t *testing.T) {
	t.Run("breaks ties on the name by ID", func(t *testing.T) {
		ts := setupOwnCompany(t)

		// More ties than twice the page of 50, added in reverse ID order, so
		// the order of the rows doesn't pass for the tiebreak
		for id := 101; id >= 1; id-- {
			ts.exec(t, `INSERT INTO production_company (id, tmdb_id, name) VALUES ($1, $1, 'Tied')`, id)
		}

		ts.exec(t, `ANALYZE production_company`)

		repo := NewProductionCompanyRepository(ts.db)

		for _, tt := range []struct {
			page  int
			first int
		}{
			{1, 1},
			{2, 51},
		} {
			companies, err := repo.ListProductionCompanies(tt.page)

			require.NoError(t, err)
			require.Len(t, companies, 50)

			for i, c := range companies {
				assert.Equal(t, strconv.Itoa(tt.first+i), c.ID, "page %d, row %d", tt.page, i)
			}
		}
	})
}
