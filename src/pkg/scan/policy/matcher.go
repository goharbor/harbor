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
	"strings"
	"time"

	"github.com/bmatcuk/doublestar"

	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
)

const day = 24 * time.Hour

// BuildArtifactQuery converts the filters of a scan policy into an artifact query
// that is evaluated by the database.
//
// repositoryIDs carries the IDs of the repositories matching the repository
// pattern, resolved by the caller; nil means the policy has no repository
// constraint. When the filters can match no artifact at all (an empty, non-nil
// repositoryIDs), matchesNothing is true and the query must not be executed.
//
// Referenced projects and labels are passed to the database as they are: a
// deleted project or label matches no artifact, so the query never widens.
func BuildArtifactQuery(filters *model.Filters, repositoryIDs []int64, now time.Time) (query *q.Query, matchesNothing bool) {
	keywords := q.KeyWords{}
	if filters == nil {
		filters = &model.Filters{}
	}
	if repositoryIDs != nil {
		if len(repositoryIDs) == 0 {
			return nil, true
		}
		keywords["RepositoryID"] = q.NewOrList(toAny(repositoryIDs))
	}
	if len(filters.ProjectIDs) > 0 {
		keywords["ProjectID"] = q.NewOrList(toAny(filters.ProjectIDs))
	}
	if len(filters.LabelIDs) > 0 {
		keywords["labels"] = q.NewAndList(toAny(filters.LabelIDs))
	}
	if filters.PushedWithinDays > 0 {
		keywords["PushTime"] = q.NewRange(now.Add(-time.Duration(filters.PushedWithinDays)*day), nil)
	}
	if filters.PulledWithinDays > 0 {
		keywords["PullTime"] = q.NewRange(now.Add(-time.Duration(filters.PulledWithinDays)*day), nil)
	}
	if len(filters.Tag) > 0 {
		// only tagged artifacts can match a tag pattern; the pattern itself is
		// evaluated by MatchTags because SQL has no doublestar support
		keywords["tags"] = "*"
	}
	return q.New(keywords), false
}

// MatchRepository reports whether the repository matches the pattern. The
// pattern is matched against the repository name without the project prefix,
// e.g. "team-a/**" matches "library/team-a/app". An empty pattern matches all.
func MatchRepository(pattern, repositoryName string) bool {
	if len(pattern) == 0 {
		return true
	}
	_, name, found := strings.Cut(repositoryName, "/")
	if !found {
		return false
	}
	return match(pattern, name)
}

// MatchTags reports whether any of the tags matches the pattern. An empty
// pattern matches all artifacts, including untagged ones; otherwise an
// untagged artifact never matches.
func MatchTags(pattern string, tags []string) bool {
	if len(pattern) == 0 {
		return true
	}
	for _, tag := range tags {
		if match(pattern, tag) {
			return true
		}
	}
	return false
}

// match treats a malformed pattern as a mismatch; patterns are validated when
// the policy is saved, so this only guards against data written by other means.
func match(pattern, name string) bool {
	ok, err := doublestar.Match(pattern, name)
	return err == nil && ok
}

func toAny(ids []int64) []any {
	values := make([]any, len(ids))
	for i, id := range ids {
		values[i] = id
	}
	return values
}
