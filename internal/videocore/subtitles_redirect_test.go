package videocore

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"seanime/internal/mkvparser"

	"github.com/stretchr/testify/require"
)

func TestFetchAndConvertSubsToRejectsPrivateRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
	}))
	defer server.Close()

	vc := &VideoCore{}
	_, err := vc.FetchAndConvertSubsTo(server.URL+"/sub.vtt", mkvparser.SubtitleTypeASS)

	require.Error(t, err)
}
