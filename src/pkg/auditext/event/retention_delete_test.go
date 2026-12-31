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

package event_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/goharbor/harbor/src/controller/event/metadata/commonevent"
	"github.com/goharbor/harbor/src/controller/event/model"
	_ "github.com/goharbor/harbor/src/pkg/auditext/event/retention"
	notifierevent "github.com/goharbor/harbor/src/pkg/notifier/event"
)

func TestRetentionDeleteAuditCapture(t *testing.T) {
	request := commonevent.Metadata{
		Ctx:           context.Background(),
		RequestMethod: http.MethodDelete,
		RequestURL:    "/api/v2.0/retentions/42",
	}

	captured, _ := request.PreCheckMetadata()
	if !captured {
		t.Fatal("expected retention policy deletion to be captured, got false")
	}

}

func TestRetentionDeleteAuditEvent(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		wantSuccess bool
	}{
		{"success", http.StatusOK, true},
		{"forbidden", http.StatusForbidden, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := commonevent.Metadata{
				Ctx:           context.Background(),
				Username:      "admin",
				RequestMethod: http.MethodDelete,
				RequestURL:    "/api/v2.0/retentions/42",
				ResponseCode:  tc.status,
			}

			var emitted notifierevent.Event
			if err := request.Resolve(&emitted); err != nil {
				t.Fatalf("resolve audit event: %v", err)
			}

			audit, ok := emitted.Data.(*model.CommonEvent)
			if !ok {
				t.Fatalf("expected a common audit event, got %T", emitted.Data)
			}
			if audit.Operator != "admin" || audit.Operation != "delete" || audit.ResourceName != "42" {
				t.Fatalf("unexpected audit event: %+v", audit)
			}
			if audit.IsSuccessful != tc.wantSuccess {
				t.Errorf("IsSuccessful = %t, want %t", audit.IsSuccessful, tc.wantSuccess)
			}
		})
	}
}
