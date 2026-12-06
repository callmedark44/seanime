package anime

import (
	"context"
	"errors"
	"testing"

	"seanime/internal/api/anilist"
	"seanime/internal/util/limiter"

	"github.com/gqlgo/gqlgenc/clientv2"
	"github.com/stretchr/testify/assert"
)

type cacheOnlyClient struct {
	anilist.AnilistClient
	completeCalls int
}

func (c *cacheOnlyClient) CompleteAnimeByID(_ context.Context, _ *int, _ ...clientv2.RequestInterceptor) (*anilist.CompleteAnimeByID, error) {
	c.completeCalls++
	return nil, errors.New("CompleteAnimeByID should not be called on a cache hit")
}

func TestFetchNormalizedMediaUsesCache(t *testing.T) {
	const id = 12345
	cache := anilist.NewCompleteAnimeCache()
	cache.Set(id, &anilist.CompleteAnime{ID: id})
	client := &cacheOnlyClient{}
	media := &NormalizedMedia{ID: id}

	err := FetchNormalizedMedia(client, limiter.NewAnilistLimiter(), cache, media)

	assert.NoError(t, err)
	assert.Equal(t, 0, client.completeCalls)
	assert.True(t, media.fetched)
}
