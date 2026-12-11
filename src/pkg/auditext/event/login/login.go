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

package login

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/goharbor/harbor/src/common/rbac"
	ctlevent "github.com/goharbor/harbor/src/controller/event"
	"github.com/goharbor/harbor/src/controller/event/metadata/commonevent"
	"github.com/goharbor/harbor/src/controller/event/model"
	"github.com/goharbor/harbor/src/lib/config"
	"github.com/goharbor/harbor/src/pkg/notifier/event"
)

func init() {
	var login = &loginResolver{}
	var logout = &logoutResolver{}
	var oidclogout = &oidcLogoutResolver{}
	commonevent.RegisterResolver(`/c/login$`, login)
	commonevent.RegisterResolver(`/c/oidc/callback.*`, login)
	commonevent.RegisterResolver(`/c/log_out$`, logout)
	commonevent.RegisterResolver(`/c/oidc/logout$`, oidclogout)
}

const (
	opLogout     = "logout"
	opLogin      = "login"
	logoutSuffix = "log_out"
)

var payloadRe = regexp.MustCompile(payloadPattern)

type loginResolver struct {
}

func (l *loginResolver) Resolve(ce *commonevent.Metadata, event *event.Event) error {
	e := &model.CommonEvent{
		Operator:             ce.Username,
		ResourceType:         rbac.ResourceUser.String(),
		ResourceName:         ce.Username,
		OcurrAt:              time.Now(),
		Operation:            opLogin,
		OperationDescription: opLogin,
		IsSuccessful:         ce.ResponseCode <= http.StatusTemporaryRedirect,
	}

	// Extract the username from payload, which is the url-encoded login form. ParseQuery keeps
	// the fields that parse even when another field is malformed, so its error is ignored.
	if len(ce.RequestPayload) > 0 {
		form, _ := url.ParseQuery(ce.RequestPayload)
		if principal := form.Get("principal"); len(principal) > 0 {
			e.ResourceName = principal
			e.Operator = principal
		}
	} else if ce.RequestMethod == http.MethodGet {
		e.IsSuccessful = true // for OIDC login event, always success
		e.Operator = ce.Username
		e.ResourceName = ce.Username
	}
	event.Topic = ctlevent.TopicCommonEvent
	event.Data = e
	return nil
}

func (l *loginResolver) PreCheck(ctx context.Context, _ string, method string) (bool, string) {
	operation := ""
	if method == http.MethodPost {
		operation = opLogin
	}
	if len(operation) == 0 {
		return false, ""
	}
	return config.AuditLogEventEnabled(ctx, fmt.Sprintf("%v_%v", operation, rbac.ResourceUser.String())), ""
}
