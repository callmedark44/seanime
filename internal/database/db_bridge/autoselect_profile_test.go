package db_bridge

import (
	"seanime/internal/database/db"
	"seanime/internal/library/anime"
	"seanime/internal/util"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAutoSelectProfilePerMediaPrecedence(t *testing.T) {
	database, err := db.NewDatabase(t.TempDir(), "autoselect_profile_test", util.NewLogger())
	require.NoError(t, err)

	global := &anime.AutoSelectProfile{Resolutions: []string{"1080p"}}
	require.NoError(t, SaveAutoSelectProfile(database, global))

	effective, err := GetAutoSelectProfileForMedia(database, 123)
	require.NoError(t, err)
	require.Equal(t, []string{"1080p"}, effective.Resolutions)
	require.Zero(t, effective.MediaID)

	perMedia := &anime.AutoSelectProfile{MediaID: 123, Resolutions: []string{"720p"}}
	require.NoError(t, SaveAutoSelectProfile(database, perMedia))

	effective, err = GetAutoSelectProfileForMedia(database, 123)
	require.NoError(t, err)
	require.Equal(t, []string{"720p"}, effective.Resolutions)
	require.Equal(t, 123, effective.MediaID)

	stillGlobal, err := GetAutoSelectProfile(database)
	require.NoError(t, err)
	require.Equal(t, []string{"1080p"}, stillGlobal.Resolutions)

	require.NoError(t, DeleteAutoSelectProfile(database, 123))
	effective, err = GetAutoSelectProfileForMedia(database, 123)
	require.NoError(t, err)
	require.Equal(t, []string{"1080p"}, effective.Resolutions)
}
