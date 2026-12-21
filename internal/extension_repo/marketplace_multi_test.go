package extension_repo

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"seanime/internal/util"

	"github.com/stretchr/testify/require"
)

func TestGetMarketplaceExtensionsMulti(t *testing.T) {
	storeA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[
			{"id":"komga","name":"Komga A","manifestURI":"https://example.com/a/komga.json"},
			{"id":"shared","name":"Shared A","manifestURI":"https://example.com/a/shared.json"}
		]`))
	}))
	defer storeA.Close()

	storeB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[
			{"id":"shared","name":"Shared B","manifestURI":"https://example.com/b/shared.json"},
			{"id":"other","name":"Other B","manifestURI":"https://example.com/b/other.json"}
		]`))
	}))
	defer storeB.Close()

	repo := &Repository{logger: util.NewLogger(), client: &http.Client{}}

	exts, err := repo.GetMarketplaceExtensionsMulti([]string{storeA.URL, "http://127.0.0.1:1/dead.json", storeB.URL})
	require.NoError(t, err)
	require.Len(t, exts, 3)

	// First store wins for duplicate IDs; dead store is tolerated.
	require.Equal(t, "komga", exts[0].ID)
	require.Equal(t, "shared", exts[1].ID)
	require.Equal(t, "Shared A", exts[1].Name)
	require.Equal(t, "other", exts[2].ID)

	// All stores failing returns an error.
	_, err = repo.GetMarketplaceExtensionsMulti([]string{"http://127.0.0.1:1/dead.json"})
	require.Error(t, err)
}
