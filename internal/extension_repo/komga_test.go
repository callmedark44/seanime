package extension_repo

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"seanime/internal/events"
	"seanime/internal/extension"
	hibikemanga "seanime/internal/extension/hibike/manga"
	"seanime/internal/goja/goja_runtime"
	"seanime/internal/util"

	"github.com/stretchr/testify/require"
)

const (
	komgaSeriesID   = "11111111-1111-1111-1111-111111111111"
	komgaBookID1    = "22222222-2222-2222-2222-222222222222"
	komgaBookID2    = "33333333-3333-3333-3333-333333333333"
	komgaBookIDEpub = "44444444-4444-4444-4444-444444444444"
	komgaReadListID = "55555555-5555-5555-5555-555555555555"
)

func komgaBook(id string, numberSort float64, number, title, mediaProfile string, epubDivina bool) map[string]any {
	return map[string]any{
		"id": id, "seriesId": komgaSeriesID, "seriesTitle": "One Piece", "name": title,
		"number": numberSort, "created": "2024-01-02T00:00:00Z", "lastModified": "2024-01-02T00:00:00Z",
		"fileLastModified": "2024-01-02T00:00:00Z", "sizeBytes": 1258291, "size": "1.2 MB",
		"media": map[string]any{
			"status": "READY", "mediaType": "application/epub+zip", "pagesCount": 2,
			"mediaProfile": mediaProfile, "epubDivinaCompatible": epubDivina,
		},
		"metadata": map[string]any{
			"title": title, "titleLock": false, "summary": "", "summaryLock": false,
			"number": number, "numberLock": false, "numberSort": numberSort, "numberSortLock": false,
			"releaseDate": "2024-03-04", "authors": []any{map[string]any{"name": "Scan Group", "role": "translator"}},
			"authorsLock": false, "tags": []any{}, "tagsLock": false,
		},
	}
}

func newMockKomga(t *testing.T, expectAPIKey, expectBasic string) *httptest.Server {
	t.Helper()

	checkAuth := func(r *http.Request) {
		if expectAPIKey != "" {
			require.Equal(t, expectAPIKey, r.Header.Get("X-API-Key"))
			return
		}
		if expectBasic != "" {
			require.Equal(t, "Basic "+expectBasic, r.Header.Get("Authorization"))
		}
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/v1/series/list", func(w http.ResponseWriter, r *http.Request) {
		checkAuth(r)
		require.Equal(t, http.MethodPost, r.Method)
		var body struct {
			Condition       map[string]any `json:"condition"`
			FullTextSearch  string         `json:"fullTextSearch"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, `One Piece\!`, body.FullTextSearch)
		require.Contains(t, fmt.Sprint(body.Condition), "isFalse")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{
			"id":"` + komgaSeriesID + `","libraryId":"lib1","name":"One Piece",
			"created":"2024-01-01T00:00:00Z","lastModified":"2024-01-01T00:00:00Z","fileLastModified":"2024-01-01T00:00:00Z",
			"booksCount":3,
			"metadata":{"status":"ONGOING","created":null,"lastModified":null,"title":"One Piece","titleSort":"One Piece","summary":"Pirates.","summaryLock":false,"readingDirection":"RIGHT_TO_LEFT","readingDirectionLock":false,"publisher":"Shueisha","publisherLock":false,"ageRating":null,"ageRatingLock":false,"language":"en","languageLock":false,"genres":["Action"],"genresLock":false,"tags":["shounen"],"tagsLock":false,"totalBookCount":null},
			"booksMetadata":{"authors":[{"name":"Eiichiro Oda","role":"writer"}],"tags":[],"releaseDate":"1997-07-22","summary":"Pirates.","summaryNumber":"","created":"2024-01-01T00:00:00Z","lastModified":"2024-01-01T00:00:00Z"}
		}],"last":true,"totalPages":1}`))
	})

	mux.HandleFunc("/api/v1/readlists", func(w http.ResponseWriter, r *http.Request) {
		checkAuth(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[],"last":true,"totalPages":1}`))
	})

	mux.HandleFunc("/api/v1/series/"+komgaSeriesID+"/books", func(w http.ResponseWriter, r *http.Request) {
		checkAuth(r)
		w.Header().Set("Content-Type", "application/json")
		books := []any{
			komgaBook(komgaBookID2, 1, "1", "Romance Dawn", "DIVINA", false),
			komgaBook(komgaBookIDEpub, 1.5, "1.5", "Epub Special", "EPUB", false),
			komgaBook(komgaBookID1, 2, "2", "Enter the Great Pirates", "DIVINA", false),
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"content": books, "last": true, "totalPages": 1})
	})

	mux.HandleFunc("/api/v1/readlists/"+komgaReadListID+"/books", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	mux.HandleFunc("/api/v1/readlists/"+komgaReadListID, func(w http.ResponseWriter, r *http.Request) {
		checkAuth(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"` + komgaReadListID + `","name":"Favorite Arc","summary":"","bookIds":["` + komgaBookID1 + `"],"createdDate":"2024-01-01T00:00:00Z","lastModifiedDate":"2024-01-01T00:00:00Z","filtered":false}`))
	})

	mux.HandleFunc("/api/v1/books/"+komgaBookID1, func(w http.ResponseWriter, r *http.Request) {
		checkAuth(r)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(komgaBook(komgaBookID1, 2, "2", "Enter the Great Pirates", "DIVINA", false))
	})

	mux.HandleFunc("/api/v1/books/"+komgaBookID1+"/pages", func(w http.ResponseWriter, r *http.Request) {
		checkAuth(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"number":2,"fileName":"p2.png","mediaType":"image/png"},
			{"number":1,"fileName":"p1.jpg","mediaType":"image/jpeg"},
			{"number":3,"fileName":"p3.cbr","mediaType":"application/x-cbr"}
		]`))
	})

	return httptest.NewServer(mux)
}

func newKomgaTestProvider(t *testing.T, values map[string]string) hibikemanga.Provider {
	t.Helper()

	raw, err := os.ReadFile("komga/komga.json")
	require.NoError(t, err)

	var ext extension.Extension
	require.NoError(t, json.Unmarshal(raw, &ext))
	require.Equal(t, extension.TypeMangaProvider, ext.Type)
	ext.SavedUserConfig = &extension.SavedUserConfig{Version: 1, Values: values}

	logger := util.NewLogger()
	runtimeManager := goja_runtime.NewManager(logger)
	wsEventManager := events.NewMockWSEventManager(logger)

	provider, _, err := NewGojaMangaProvider(&ext, ext.Language, logger, runtimeManager, wsEventManager)
	require.NoError(t, err)
	return provider
}

func TestKomgaProvider(t *testing.T) {
	srv := newMockKomga(t, "test-api-key", "")
	defer srv.Close()

	provider := newKomgaTestProvider(t, map[string]string{
		"address": srv.URL,
		"apiKey":  "test-api-key",
	})

	results, err := provider.Search(hibikemanga.SearchOptions{Query: "One Piece!"})
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, "series:"+komgaSeriesID, results[0].ID)
	require.Equal(t, "One Piece", results[0].Title)
	require.Equal(t, 1997, results[0].Year)
	require.True(t, strings.HasSuffix(results[0].Image, "/api/v1/series/"+komgaSeriesID+"/thumbnail"))
	require.Equal(t, "test-api-key", results[0].ImageHeaders["X-API-Key"])

	chapters, err := provider.FindChapters("series:" + komgaSeriesID)
	require.NoError(t, err)
	require.Len(t, chapters, 2, "EPUB book must be filtered out")
	require.Equal(t, "2", chapters[0].Chapter)
	require.Equal(t, "2 - Enter the Great Pirates (1.2 MB)", chapters[0].Title)
	require.Equal(t, "Scan Group", chapters[0].Scanlator)
	require.Equal(t, "2024-03-04", chapters[0].UpdatedAt)
	require.Equal(t, uint(0), chapters[0].Index)
	require.Equal(t, "1", chapters[1].Chapter)
	require.Equal(t, uint(1), chapters[1].Index)

	pages, err := provider.FindChapterPages("book:" + komgaBookID1)
	require.NoError(t, err)
	require.Len(t, pages, 3)
	require.Equal(t, 0, pages[0].Index)
	require.True(t, strings.HasSuffix(pages[0].URL, "/pages/1"))
	require.False(t, strings.Contains(pages[0].URL, "convert="))
	require.True(t, strings.HasSuffix(pages[2].URL, "/pages/3?convert=png"))
	require.Equal(t, "test-api-key", pages[0].Headers["X-API-Key"])

	rlChapters, err := provider.FindChapters("readlist:" + komgaReadListID)
	require.NoError(t, err)
	require.Len(t, rlChapters, 1)
	require.Equal(t, "One Piece 2 - Enter the Great Pirates (1.2 MB)", rlChapters[0].Title)
	require.Equal(t, "1", rlChapters[0].Chapter)
}

func TestKomgaProviderBasicAuth(t *testing.T) {
	basic := base64.StdEncoding.EncodeToString([]byte("admin@example.com:s3cret"))
	srv := newMockKomga(t, "", basic)
	defer srv.Close()

	provider := newKomgaTestProvider(t, map[string]string{
		"address":  srv.URL,
		"username": "admin@example.com",
		"password": "s3cret",
	})

	results, err := provider.Search(hibikemanga.SearchOptions{Query: "One Piece!"})
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, "Basic "+basic, results[0].ImageHeaders["Authorization"])
}
