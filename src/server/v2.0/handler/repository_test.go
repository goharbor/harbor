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

package handler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	commonmodels "github.com/goharbor/harbor/src/common/models"
	"github.com/goharbor/harbor/src/common/security"
	"github.com/goharbor/harbor/src/common/security/local"
	robotSec "github.com/goharbor/harbor/src/common/security/robot"
	robotCtr "github.com/goharbor/harbor/src/controller/robot"
	"github.com/goharbor/harbor/src/lib/q"
	pkgmodels "github.com/goharbor/harbor/src/pkg/project/models"
	securitytesting "github.com/goharbor/harbor/src/testing/common/security"
	projecttesting "github.com/goharbor/harbor/src/testing/controller/project"
)

// TestListAuthorizedProjectIDs verifies the project query built for listing
// repositories across all accessible projects: an authenticated local user
// must see projects they are a member of, public projects and internal
// (auth_only) projects, so the member query is widened with both WithPublic
// and WithAuthOnly.
func TestListAuthorizedProjectIDs(t *testing.T) {
	t.Run("authenticated local user queries member with WithAuthOnly", func(t *testing.T) {
		projectCtl := projecttesting.NewController(t)
		api := &repositoryAPI{proCtl: projectCtl}

		projectCtl.On("List", mock.Anything, mock.MatchedBy(func(query *q.Query) bool {
			member, ok := query.Keywords["member"].(*pkgmodels.MemberQuery)
			if !ok {
				return false
			}
			return member.UserID == 1 && member.WithPublic && member.WithAuthOnly
		}), mock.Anything).Return([]*pkgmodels.Project{{ProjectID: 1}, {ProjectID: 2}}, nil).Once()

		user := &commonmodels.User{UserID: 1, Username: "member-user"}
		secCtx := local.NewSecurityContext(user)
		ctx := security.NewContext(context.Background(), secCtx)

		ids, err := api.listAuthorizedProjectIDs(ctx)
		require.NoError(t, err)
		require.Equal(t, []int64{1, 2}, ids)
		projectCtl.AssertExpectations(t)
	})

	t.Run("project level robot queries names with WithAuthOnly", func(t *testing.T) {
		projectCtl := projecttesting.NewController(t)
		api := &repositoryAPI{proCtl: projectCtl}

		projectCtl.On("List", mock.Anything, mock.MatchedBy(func(query *q.Query) bool {
			names, ok := query.Keywords["names"].(*pkgmodels.NamesQuery)
			if !ok {
				return false
			}
			return names.WithPublic && names.WithAuthOnly && len(names.Names) == 1 && names.Names[0] == "my-project"
		}), mock.Anything).Return([]*pkgmodels.Project{{ProjectID: 7}}, nil).Once()

		r := &robotCtr.Robot{
			Permissions: []*robotCtr.Permission{
				{Namespace: "my-project"},
			},
		}
		secCtx := robotSec.NewSecurityContext(r)
		ctx := security.NewContext(context.Background(), secCtx)

		ids, err := api.listAuthorizedProjectIDs(ctx)
		require.NoError(t, err)
		require.Equal(t, []int64{7}, ids)
		projectCtl.AssertExpectations(t)
	})

	t.Run("anonymous user queries public projects only", func(t *testing.T) {
		projectCtl := projecttesting.NewController(t)
		api := &repositoryAPI{proCtl: projectCtl}

		projectCtl.On("List", mock.Anything, mock.MatchedBy(func(query *q.Query) bool {
			public, ok := query.Keywords["public"].(bool)
			if !ok {
				return false
			}
			_, hasMember := query.Keywords["member"]
			return public && !hasMember
		}), mock.Anything).Return([]*pkgmodels.Project{{ProjectID: 3}}, nil).Once()

		sec := securitytesting.NewContext(t)
		sec.On("IsAuthenticated").Return(false)
		ctx := security.NewContext(context.Background(), sec)

		ids, err := api.listAuthorizedProjectIDs(ctx)
		require.NoError(t, err)
		require.Equal(t, []int64{3}, ids)
		projectCtl.AssertExpectations(t)
	})
}
