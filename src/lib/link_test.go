// Copyright Project Harbor Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package lib

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMethodsOfLink(t *testing.T) {
	str := `<http://example.com/TheBook/chapter2>; rel="previous"; title="previous chapter" , <http://example.com/TheBook/chapter4>; rel="next"; title="next chapter"`
	links := ParseLinks(str)
	require.Len(t, links, 2)
	assert.Equal(t, "http://example.com/TheBook/chapter2", links[0].URL)
	assert.Equal(t, "previous", links[0].Rel)
	assert.Equal(t, "previous chapter", links[0].Attrs["title"])
	assert.Equal(t, "http://example.com/TheBook/chapter4", links[1].URL)
	assert.Equal(t, "next", links[1].Rel)
	assert.Equal(t, "previous", links[0].Rel)
	assert.Equal(t, "next chapter", links[1].Attrs["title"])

	s := links.String()
	assert.Equal(t, str, s)
}

func TestParseLinksWithSeparatorsInURLAndQuotedString(t *testing.T) {
	// the Link header that Harbor returns for "?q=name=~foo,public=true&page_size=10"
	str := `</api/v2.0/projects?page=1&page_size=10&q=name=~foo,public=true>; rel="prev" , </api/v2.0/projects?page=3&page_size=10&q=name=~foo,public=true>; rel="next"`
	links := ParseLinks(str)
	require.Len(t, links, 2)
	assert.Equal(t, "/api/v2.0/projects?page=1&page_size=10&q=name=~foo,public=true", links[0].URL)
	assert.Equal(t, "prev", links[0].Rel)
	assert.Equal(t, "/api/v2.0/projects?page=3&page_size=10&q=name=~foo,public=true", links[1].URL)
	assert.Equal(t, "next", links[1].Rel)
	assert.Equal(t, str, links.String())

	links = ParseLinks(`<http://example.com/a;v=1?b=2>; rel="next"; title="c, d; e"`)
	require.Len(t, links, 1)
	assert.Equal(t, "http://example.com/a;v=1?b=2", links[0].URL)
	assert.Equal(t, "next", links[0].Rel)
	assert.Equal(t, "c, d; e", links[0].Attrs["title"])
}

func TestParseLinksMalformed(t *testing.T) {
	for _, str := range []string{
		``,
		`,`,
		`<`,
		`>`,
		`;`,
		`"`,
		`<http://example.com/a`,
		`<http://example.com/a; rel="next"`,
		`rel="next"`,
	} {
		assert.Empty(t, ParseLinks(str), str)
	}

	links := ParseLinks(`<http://example.com/a>; rel="next",`)
	require.Len(t, links, 1)
	assert.Equal(t, "http://example.com/a", links[0].URL)
	assert.Equal(t, "next", links[0].Rel)

	links = ParseLinks(`<http://example.com/a>; title="x, <http://example.com/b>; rel="next"`)
	require.Len(t, links, 1)
	assert.Equal(t, "http://example.com/a", links[0].URL)
	assert.Empty(t, links[0].Rel)
}
