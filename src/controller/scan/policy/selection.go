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
	"context"
	"fmt"
	"time"

	"github.com/goharbor/harbor/src/controller/artifact"
	"github.com/goharbor/harbor/src/controller/scan"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/q"
	scanpolicy "github.com/goharbor/harbor/src/pkg/scan/policy"
	"github.com/goharbor/harbor/src/pkg/scan/policy/model"
)

// maxRepositoryIDs bounds the repository IDs passed to the database for a repository
// pattern; when more repositories match, the pattern is evaluated per artifact instead.
const maxRepositoryIDs = 1000

// missingRefs lists the projects and labels a policy references that no longer exist.
type missingRefs struct {
	ProjectIDs []int64 `json:"project_ids,omitempty"`
	LabelIDs   []int64 `json:"label_ids,omitempty"`
}

func (m missingRefs) empty() bool {
	return len(m.ProjectIDs) == 0 && len(m.LabelIDs) == 0
}

// referenceError reports deleted references that would make a run select more artifacts
// than the policy did when it was saved, so the run must not happen.
type referenceError struct {
	missing missingRefs
}

func (e *referenceError) Error() string {
	if len(e.missing.LabelIDs) > 0 {
		return fmt.Sprintf("the referenced labels %v are deleted", e.missing.LabelIDs)
	}
	return fmt.Sprintf("all the referenced projects %v are deleted", e.missing.ProjectIDs)
}

// selection describes the artifacts a run of a policy scans.
type selection struct {
	query *q.Query
	match scan.ArtifactMatcher
	// matchesNothing is set when no artifact can match, the query must not be run then
	matchesNothing bool
	// missing lists deleted references that only narrow the selection
	missing missingRefs
}

// resolve turns the filters of a policy into a selection. It fails closed: deleted
// references never widen the selection, and a referenceError is returned instead
// when they would.
func (c *controller) resolve(ctx context.Context, filters *model.Filters, now time.Time) (*selection, error) {
	f := model.Filters{}
	if filters != nil {
		f = *filters
	}
	sel := &selection{}

	// projects are OR-ed: a deleted project narrows the selection, unless all are gone
	if len(f.ProjectIDs) > 0 {
		existing, missing, err := c.existingProjects(ctx, f.ProjectIDs)
		if err != nil {
			return nil, err
		}
		if len(existing) == 0 {
			return nil, &referenceError{missing: missingRefs{ProjectIDs: missing}}
		}
		f.ProjectIDs, sel.missing.ProjectIDs = existing, missing
	}

	// labels are AND-ed: any deleted label would widen the selection
	if len(f.LabelIDs) > 0 {
		missing, err := c.missingLabels(ctx, f.LabelIDs)
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			return nil, &referenceError{missing: missingRefs{ProjectIDs: sel.missing.ProjectIDs, LabelIDs: missing}}
		}
	}

	var repositoryIDs []int64
	repositoryPattern := ""
	if len(f.Repository) > 0 {
		ids, all, err := c.matchingRepositories(ctx, f.Repository, f.ProjectIDs)
		if err != nil {
			return nil, err
		}
		switch {
		case all, len(ids) > maxRepositoryIDs:
			// matched per artifact, which also covers the repositories created during the run
			repositoryPattern = f.Repository
		default:
			repositoryIDs = ids
		}
	}

	sel.query, sel.matchesNothing = scanpolicy.BuildArtifactQuery(&f, repositoryIDs, now)
	sel.match = c.matcher(repositoryPattern, f.Tag)
	return sel, nil
}

// matcher returns the per-artifact checks that the database cannot evaluate, or nil when there is none.
func (c *controller) matcher(repositoryPattern, tagPattern string) scan.ArtifactMatcher {
	if len(repositoryPattern) == 0 && len(tagPattern) == 0 {
		return nil
	}
	return func(ctx context.Context, art *artifact.Artifact) (bool, error) {
		if !scanpolicy.MatchRepository(repositoryPattern, art.RepositoryName) {
			return false, nil
		}
		if len(tagPattern) == 0 {
			return true, nil
		}
		// the tags are loaded here instead of by the artifact controller, which ignores
		// tag errors: a failure must end the run rather than skip the artifact
		tags, err := c.tagMgr.List(ctx, q.New(q.KeyWords{"ArtifactID": art.ID}))
		if err != nil {
			return false, errors.Wrapf(err, "failed to list the tags of artifact %d", art.ID)
		}
		names := make([]string, 0, len(tags))
		for _, t := range tags {
			names = append(names, t.Name)
		}
		return scanpolicy.MatchTags(tagPattern, names), nil
	}
}

// existingProjects splits the project IDs into the existing and the deleted ones.
func (c *controller) existingProjects(ctx context.Context, ids []int64) (existing, missing []int64, err error) {
	for _, id := range ids {
		p, err := c.projectMgr.Get(ctx, id)
		if errors.IsNotFoundErr(err) || (err == nil && p.Deleted) {
			missing = append(missing, id)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		existing = append(existing, id)
	}
	return existing, missing, nil
}

// missingLabels returns the deleted labels among the label IDs.
func (c *controller) missingLabels(ctx context.Context, ids []int64) ([]int64, error) {
	var missing []int64
	for _, id := range ids {
		l, err := c.labelMgr.Get(ctx, id)
		if errors.IsNotFoundErr(err) || (err == nil && l.Deleted) {
			missing = append(missing, id)
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	return missing, nil
}

// matchingRepositories returns the IDs of the repositories in the projects (all projects
// when empty) that match the pattern, and whether every listed repository matched.
func (c *controller) matchingRepositories(ctx context.Context, pattern string, projectIDs []int64) ([]int64, bool, error) {
	query := q.New(q.KeyWords{})
	if len(projectIDs) > 0 {
		values := make([]any, len(projectIDs))
		for i, id := range projectIDs {
			values[i] = id
		}
		query.Keywords["ProjectID"] = q.NewOrList(values)
	}
	repositories, err := c.repoMgr.List(ctx, query)
	if err != nil {
		return nil, false, err
	}
	// not nil, so an empty result means that no repository matches
	ids := make([]int64, 0)
	for _, repo := range repositories {
		if scanpolicy.MatchRepository(pattern, repo.Name) {
			ids = append(ids, repo.RepositoryID)
		}
	}
	return ids, len(repositories) > 0 && len(ids) == len(repositories), nil
}
