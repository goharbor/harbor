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

package policy

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
)

var now = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func TestBuildArtifactQueryWithoutFilters(t *testing.T) {
	for _, filters := range []*model.Filters{nil, {}} {
		query, nothing := BuildArtifactQuery(filters, nil, now)
		assert.False(t, nothing)
		require.NotNil(t, query)
		assert.Empty(t, query.Keywords)
	}
}

func TestBuildArtifactQueryWithAllFilters(t *testing.T) {
	filters := &model.Filters{
		ProjectIDs:       []int64{1, 2},
		Repository:       "team-a/**",
		Tag:              "release-*",
		LabelIDs:         []int64{7},
		PushedWithinDays: 7,
		PulledWithinDays: 30,
	}
	query, nothing := BuildArtifactQuery(filters, []int64{10, 11}, now)
	require.False(t, nothing)

	kw := query.Keywords
	assert.Equal(t, q.NewOrList([]any{int64(10), int64(11)}), kw["RepositoryID"])
	assert.Equal(t, q.NewOrList([]any{int64(1), int64(2)}), kw["ProjectID"])
	assert.Equal(t, q.NewAndList([]any{int64(7)}), kw["labels"])
	assert.Equal(t, q.NewRange(now.Add(-7*day), nil), kw["PushTime"])
	assert.Equal(t, q.NewRange(now.Add(-30*day), nil), kw["PullTime"])
	assert.Equal(t, "*", kw["tags"], "a tag pattern must exclude untagged artifacts in SQL")
}

func TestBuildArtifactQueryNoMatchingRepository(t *testing.T) {
	query, nothing := BuildArtifactQuery(&model.Filters{Repository: "none/**"}, []int64{}, now)
	assert.True(t, nothing)
	assert.Nil(t, query)
}

func TestBuildArtifactQueryKeepsReferencedProjects(t *testing.T) {
	// projects are never pruned here: a deleted project matches nothing in SQL,
	// so a policy can never widen to all projects
	query, nothing := BuildArtifactQuery(&model.Filters{ProjectIDs: []int64{404}}, nil, now)
	require.False(t, nothing)
	assert.Equal(t, q.NewOrList([]any{int64(404)}), query.Keywords["ProjectID"])
}

func TestMatchRepository(t *testing.T) {
	cases := []struct {
		pattern, repo string
		want          bool
	}{
		{"", "library/nginx", true},
		{"**", "library/team-a/app", true},
		{"team-a/**", "library/team-a/app", true},
		{"team-a/**", "library/team-b/app", false},
		{"nginx", "library/nginx", true},
		{"nginx", "library/nginx-dev", false},
		{"nginx*", "library/nginx-dev", true},
		{"{nginx,redis}", "library/redis", true},
		{"team-a/[", "library/team-a/x", false},
		{"nginx", "no-project-prefix", false},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, MatchRepository(c.pattern, c.repo), "pattern %q repo %q", c.pattern, c.repo)
	}
}

func TestMatchTags(t *testing.T) {
	assert.True(t, MatchTags("", nil), "no tag filter matches untagged artifacts")
	assert.True(t, MatchTags("", []string{"latest"}))
	assert.False(t, MatchTags("release-*", nil), "untagged artifacts never match a tag filter")
	assert.False(t, MatchTags("release-*", []string{}))
	assert.True(t, MatchTags("release-*", []string{"latest", "release-1.0"}))
	assert.False(t, MatchTags("release-*", []string{"latest", "dev"}))
	assert.True(t, MatchTags("v1.{0,1}.*", []string{"v1.1.3"}))
	assert.False(t, MatchTags("v1.[0-", []string{"v1.0"}))
}
