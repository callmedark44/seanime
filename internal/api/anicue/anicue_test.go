package anicue

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const upcomingPage = `<script>self.__next_f.push([1,"2f:[[\"$\",\"$L39\",null,{\"anilistId\":30026,\"type\":\"manga\",\"initialTitle\":{\"title\":\"Hunter x Hunter\",\"next_airing_at\":\"2026-12-20T15:00:00+00:00\",\"next_airing_episode\":421,\"initialReleases\":[{\"chapter_number\":421,\"scheduled_at\":\"2026-12-20T15:00:00+00:00\",\"is_prediction\":true,\"verification_status\":\"checking\"}]}}"])</script>`

func TestClientGetUpcomingChapter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/manga/30026/x", r.URL.Path)
		_, _ = w.Write([]byte(upcomingPage))
	}))
	defer server.Close()

	client := &Client{httpClient: server.Client(), baseURL: server.URL}
	chapter, err := client.GetUpcomingChapter(context.Background(), 30026)
	require.NoError(t, err)
	require.Equal(t, &UpcomingChapter{
		MediaId:       30026,
		ChapterNumber: 421,
		AirAt:         time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC).Unix(),
		IsEstimate:    true,
	}, chapter)
}

func TestParseChapterHistory(t *testing.T) {
	page := `{"name":"#253","subtitle":"x","released_at":"2026-11-16T15:00:00.000Z","chapter_number":253}` +
		`{"chapter_number":252,"scheduled_at":"2026-11-09T15:00:00+00:00"}` +
		`{"chapter_number":254,"scheduled_at":"2026-12-21T15:00:00+00:00","is_prediction":true}` +
		`{"chapter_number":253,"released_at":"2026-11-16T15:00:00.000Z"}` +
		`{"unrelated":1}`

	history := ParseChapterHistory(132029, []byte(page))
	require.Len(t, history, 2)
	require.Equal(t, 253, history[0].ChapterNumber)
	require.Equal(t, time.Date(2026, 11, 16, 15, 0, 0, 0, time.UTC).Unix(), history[0].AirAt)
	require.Equal(t, 252, history[1].ChapterNumber)
	require.False(t, history[0].IsEstimate)
}

func TestParseUpcomingChapterMissing(t *testing.T) {
	_, err := ParseUpcomingChapter(1, []byte(`<html>not tracked</html>`))
	require.ErrorIs(t, err, ErrNoUpcomingChapter)
}
