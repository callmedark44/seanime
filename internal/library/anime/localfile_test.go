package anime_test

import (
	"runtime"
	"seanime/internal/library/anime"
	"testing"

	"github.com/5rahim/habari"
	"github.com/stretchr/testify/assert"
)

func TestNewLocalFileParsedData_EpisodeRange(t *testing.T) {
	data := anime.NewLocalFileParsedData("Jujutsu Kaisen S01 - 01-13.mkv", &habari.Metadata{
		EpisodeNumber: []string{"01", "13"},
	})

	assert.Equal(t, "01", data.Episode)
	assert.Equal(t, []string{"01", "13"}, data.EpisodeRange)
}

func TestNewLocalFile_SingleDigitEpisode(t *testing.T) {
	lf := anime.NewLocalFile("/mnt/Anime/Chitose/1.mkv", "/mnt/Anime")
	assert.Equal(t, "1", lf.ParsedData.Episode)
	assert.Empty(t, lf.ParsedData.Title)

	lf = anime.NewLocalFile("/mnt/Anime/Chitose/9.mkv", "/mnt/Anime")
	assert.Equal(t, "9", lf.ParsedData.Episode)
	assert.Empty(t, lf.ParsedData.Title)

	lf = anime.NewLocalFile("/mnt/Anime/Chitose/10.mkv", "/mnt/Anime")
	assert.Equal(t, "10", lf.ParsedData.Episode)
	assert.Empty(t, lf.ParsedData.Title)
}

func TestNewLocalFile(t *testing.T) {

	tests := []struct {
		path              string
		libraryPath       string
		expectedNbFolders int
		expectedFilename  string
		os                string
	}{
		{
			path:              "E:\\Anime\\Bungou Stray Dogs 5th Season\\[SubsPlease] Bungou Stray Dogs - 61 (1080p) [F609B947].mkv",
			libraryPath:       "E:\\Anime",
			expectedFilename:  "[SubsPlease] Bungou Stray Dogs - 61 (1080p) [F609B947].mkv",
			expectedNbFolders: 1,
			os:                "windows",
		},
		{
			path:              "E:\\Anime\\Bungou Stray Dogs 5th Season\\[SubsPlease] Bungou Stray Dogs - 61 (1080p) [F609B947].mkv",
			libraryPath:       "E:/ANIME",
			expectedFilename:  "[SubsPlease] Bungou Stray Dogs - 61 (1080p) [F609B947].mkv",
			expectedNbFolders: 1,
			os:                "windows",
		},
		{
			path:              "/mnt/Anime/Bungou Stray Dogs/Bungou Stray Dogs 5th Season/[SubsPlease] Bungou Stray Dogs - 61 (1080p) [F609B947].mkv",
			libraryPath:       "/mnt/Anime",
			expectedFilename:  "[SubsPlease] Bungou Stray Dogs - 61 (1080p) [F609B947].mkv",
			expectedNbFolders: 2,
			os:                "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if tt.os != "" {
				if tt.os != runtime.GOOS {
					t.Skipf("skipping test for %s", tt.path)
				}
			}

			lf := anime.NewLocalFile(tt.path, tt.libraryPath)

			if assert.NotNil(t, lf) {
				assert.Equal(t, tt.expectedNbFolders, len(lf.ParsedFolderData))
				assert.Equal(t, tt.expectedFilename, lf.Name)
			}
		})
	}
}
