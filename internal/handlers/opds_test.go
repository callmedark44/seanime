package handlers

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOPDSHelpers(t *testing.T) {
	require.Equal(t, "a&amp;b&lt;c", opdsEscape("a&b<c"))
	require.Equal(t, "image/png", opdsPageContentType("/tmp/page.png"))
	require.Equal(t, "image/jpeg", opdsPageContentType("/tmp/page.unknown"))

	var b strings.Builder
	opdsWriteLink(&b, "subsection", "http://host/a?x=1&y=2", opdsContentType, "navigation")
	require.Equal(t, `<link rel="subsection" href="http://host/a?x=1&amp;y=2" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>`, b.String())
}
