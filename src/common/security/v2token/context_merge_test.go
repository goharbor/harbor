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

package v2token

import (
	"context"
	"testing"

	registry_token "github.com/docker/distribution/registry/auth/token"
	"github.com/stretchr/testify/assert"

	"github.com/goharbor/harbor/src/common/rbac"
)

func TestNewMergesActionsForSameProject(t *testing.T) {
	access := []*registry_token.ResourceActions{
		{Type: "repository", Name: "library/app", Actions: []string{"push"}},
		{Type: "repository", Name: "library/base", Actions: []string{"pull"}},
		{Type: "repository", Name: "library/empty", Actions: []string{}},
	}
	sc := New(context.Background(), "alice", access).(*tokenSecurityCtx)
	perms := sc.accessMap["library"]
	assert.Contains(t, perms, rbac.ActionPush, "push from earlier entry in same project must be preserved")
	assert.Contains(t, perms, rbac.ActionPull, "pull from later entry in same project must be merged")
}
