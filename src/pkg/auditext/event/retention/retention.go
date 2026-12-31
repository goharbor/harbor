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

package retention

import (
	"context"
	"net/http"

	"github.com/goharbor/harbor/src/common/rbac"
	"github.com/goharbor/harbor/src/controller/event/metadata/commonevent"
	"github.com/goharbor/harbor/src/pkg/auditext/event"
)

const urlPattern = `^/api/v2\.0/retentions/([0-9]+)(?:\?.*)?$`

type resolver struct {
	event.Resolver
}

func init() {
	commonevent.RegisterResolver(urlPattern, &resolver{
		Resolver: event.Resolver{
			ResourceType:      rbac.ResourceTagRetention.String(),
			ResourceIDPattern: urlPattern,
			SucceedCodes:      []int{http.StatusOK},
		},
	})
}

func (r *resolver) PreCheck(ctx context.Context, url, method string) (bool, string) {
	if method != http.MethodDelete {
		return false, ""
	}

	return r.Resolver.PreCheck(ctx, url, method)
}
