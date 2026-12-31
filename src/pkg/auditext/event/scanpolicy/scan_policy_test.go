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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ctlevent "github.com/goharbor/harbor/src/controller/event"
	"github.com/goharbor/harbor/src/controller/event/metadata/commonevent"
	"github.com/goharbor/harbor/src/controller/event/model"
	"github.com/goharbor/harbor/src/pkg/auditext/event"
	auditmodel "github.com/goharbor/harbor/src/pkg/auditext/model"
	notifierevent "github.com/goharbor/harbor/src/pkg/notifier/event"
)

// resolve resolves the request with a stubbed name lookup, as the real one reads the database.
func resolve(t *testing.T, ce *commonevent.Metadata) *model.CommonEvent {
	resolver := &event.Resolver{
		ResourceType:      resourceType,
		SucceedCodes:      []int{http.StatusCreated, http.StatusOK},
		ShouldResolveName: true,
		IDToNameFunc:      func(string) string { return "prod-weekly" },
		ResourceIDPattern: urlPattern,
	}
	evt := &notifierevent.Event{}
	require.NoError(t, resolver.Resolve(ce, evt))
	require.Equal(t, ctlevent.TopicCommonEvent, evt.Topic)
	e, ok := evt.Data.(*model.CommonEvent)
	require.True(t, ok)
	return e
}

func TestResolverRegistered(t *testing.T) {
	resolvers := commonevent.Resolvers()
	assert.NotNil(t, resolvers[`^/api/v2.0/system/scanPolicies$`])
	assert.NotNil(t, resolvers[urlPattern])
}

func TestEventTypesListed(t *testing.T) {
	for _, op := range []string{"create", "update", "delete"} {
		assert.Contains(t, auditmodel.EventTypes, op+"_"+resourceType)
	}
}

func TestCreateResolved(t *testing.T) {
	e := resolve(t, &commonevent.Metadata{
		Username:         "admin",
		RequestMethod:    http.MethodPost,
		RequestURL:       "/api/v2.0/system/scanPolicies",
		ResponseLocation: "/api/v2.0/system/scanPolicies/5",
		ResponseCode:     http.StatusCreated,
	})
	assert.Equal(t, "create", e.Operation)
	assert.Equal(t, resourceType, e.ResourceType)
	assert.Equal(t, "prod-weekly", e.ResourceName)
	assert.Equal(t, "admin", e.Operator)
	assert.True(t, e.IsSuccessful)
}

func TestUpdateResolved(t *testing.T) {
	e := resolve(t, &commonevent.Metadata{
		Username:      "admin",
		RequestMethod: http.MethodPut,
		RequestURL:    "/api/v2.0/system/scanPolicies/5",
		ResponseCode:  http.StatusOK,
	})
	assert.Equal(t, "update", e.Operation)
	assert.Equal(t, "prod-weekly", e.ResourceName)
	assert.True(t, e.IsSuccessful)
}

func TestFailedDeleteRecorded(t *testing.T) {
	e := resolve(t, &commonevent.Metadata{
		Username:      "admin",
		RequestMethod: http.MethodDelete,
		RequestURL:    "/api/v2.0/system/scanPolicies/5",
		ResponseCode:  http.StatusConflict,
	})
	assert.Equal(t, "delete", e.Operation)
	assert.False(t, e.IsSuccessful)
}
