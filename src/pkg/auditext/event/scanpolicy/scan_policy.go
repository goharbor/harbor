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

package scanpolicy

import (
	"net/http"
	"strconv"

	"github.com/goharbor/harbor/src/controller/event/metadata/commonevent"
	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/pkg/auditext/event"
	"github.com/goharbor/harbor/src/pkg/scan/policy"
)

const (
	// resourceType is the resource type of the audit log, which makes the event types
	// create_scan_policy, update_scan_policy and delete_scan_policy
	resourceType = "scan_policy"
	urlPattern   = `^/api/v2.0/system/scanPolicies/(\d+)$`
)

func init() {
	resolver := &event.Resolver{
		ResourceType:      resourceType,
		SucceedCodes:      []int{http.StatusCreated, http.StatusOK},
		ShouldResolveName: true,
		IDToNameFunc:      policyIDToName,
		ResourceIDPattern: urlPattern,
	}
	commonevent.RegisterResolver(`^/api/v2.0/system/scanPolicies$`, resolver)
	commonevent.RegisterResolver(urlPattern, resolver)
}

// policyIDToName resolves a scan policy ID to its name, so the audit log records the
// name of a created or renamed policy, and of a deleted one before it is gone.
func policyIDToName(id string) string {
	policyID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		log.Errorf("failed to parse the scan policy ID %s: %v", id, err)
		return ""
	}
	// a fresh ORM context, independent of the request transaction
	p, err := policy.Mgr.Get(orm.Context(), policyID)
	if err != nil {
		log.Errorf("failed to get the scan policy %d: %v", policyID, err)
		return ""
	}
	return p.Name
}
