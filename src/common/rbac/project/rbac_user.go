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

package project

import (
	"github.com/goharbor/harbor/src/common/rbac"
	"github.com/goharbor/harbor/src/pkg/permission/types"
	"github.com/goharbor/harbor/src/pkg/project/models"
)

type rbacUser struct {
	project      *models.Project
	username     string
	projectRoles []*projectRBACRole
	policies     []*types.Policy

	// isAuthenticated reports whether the visitor is an authenticated
	// principal (local user, robot, etc.) rather than an anonymous one.
	// It gates the public-equivalent read policies handed out for
	// auth_only projects.
	isAuthenticated bool
}

// GetUserName returns username of the visitor
func (pru *rbacUser) GetUserName() string {
	return pru.username
}

// GetPolicies returns policies of the visitor
func (pru *rbacUser) GetPolicies() []*types.Policy {
	policies := pru.policies

	// Any member of the project — i.e. a user assigned at least one role in it —
	// can view the project itself (self:read gates GetProject/RequireProjectAccess).
	// Built-in roles also carry self:read in rolePoliciesMap; granting it here
	// makes baseline visibility a property of membership, so custom roles (whose
	// self:* is intentionally not selectable in the ScopeRole catalog) obtain it
	// too, without seeding anything into the database.
	if len(pru.projectRoles) > 0 {
		policies = append(policies, &types.Policy{
			Resource: NewNamespace(pru.project.ProjectID).Resource(rbac.ResourceSelf),
			Action:   rbac.ActionRead,
		})
	}

	if pru.project.IsPublic() {
		policies = append(policies, getPoliciesForPublicProject(pru.project.ProjectID)...)
	} else if pru.project.IsAuthOnly() && pru.isAuthenticated {
		// auth_only projects grant the same read-only policies as public
		// ones, but only to authenticated users — never to anonymous ones
		policies = append(policies, getPoliciesForPublicProject(pru.project.ProjectID)...)
	}

	return policies
}

// GetRoles returns roles of the visitor
func (pru *rbacUser) GetRoles() []types.RBACRole {
	roles := []types.RBACRole{}
	for _, r := range pru.projectRoles {
		roles = append(roles, r)
	}

	return roles
}
