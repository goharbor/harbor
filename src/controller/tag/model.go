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

package tag

import (
	"github.com/goharbor/harbor/src/pkg/tag/model/tag"
)

// Tag is the overall view of tag
type Tag struct {
	tag.Tag
	Immutable bool `json:"immutable"`
}

// Option is used to specify the properties returned when listing/getting tags
type Option struct {
	WithImmutableStatus bool
}

// EnsureOption customizes the behavior of Ensure
type EnsureOption func(*EnsureOptions)

// EnsureOptions holds the options for Ensure
type EnsureOptions struct {
	// RefreshPushTime refreshes the tag's push time when the tag already
	// exists and already points at the artifact. It should only be set for
	// a genuine client push, not for internal ensures such as proxy-cache
	// fills or artifact copies, so that those do not keep the artifact
	// alive under a "pushed within the last N days" retention rule.
	RefreshPushTime bool
}

// WithRefreshPushTime returns an EnsureOption that refreshes the push time
// of an existing tag that already points at the artifact
func WithRefreshPushTime() EnsureOption {
	return func(o *EnsureOptions) {
		o.RefreshPushTime = true
	}
}
