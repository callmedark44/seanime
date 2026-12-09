package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRewriteSelfRequestURL(t *testing.T) {
	external := "https://seanime.example.com"
	internal := "http://127.0.0.1:43211"

	assert.Equal(t,
		"http://127.0.0.1:43211/api/v1/mediastream/subs/0.srt?token=abc",
		rewriteSelfRequestURL("https://seanime.example.com/api/v1/mediastream/subs/0.srt?token=abc", external, internal))
	assert.Equal(t,
		"https://elsewhere.example.com/api/v1/mediastream/subs/0.srt",
		rewriteSelfRequestURL("https://elsewhere.example.com/api/v1/mediastream/subs/0.srt", external, internal))
	assert.Equal(t, "not a url", rewriteSelfRequestURL("not a url", external, internal))
	assert.Equal(t, "http://example.com/a", rewriteSelfRequestURL("http://example.com/a", "", internal))
}

func TestRewriteSelfRequestURLPreservesPaths(t *testing.T) {
	assert.Equal(t,
		"http://127.0.0.1:43211/seanime/api/v1/subs?x=1",
		rewriteSelfRequestURL("https://seanime.example.com/seanime/api/v1/subs?x=1", "https://seanime.example.com/seanime", "http://127.0.0.1:43211"))
}
