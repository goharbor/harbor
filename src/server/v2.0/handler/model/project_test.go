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

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/goharbor/harbor/src/controller/project"
)

func TestProjectToSwaggerVisibility(t *testing.T) {
	cases := []struct {
		metadata map[string]string
		want     string
	}{
		{map[string]string{"public": "true"}, "public"},
		{map[string]string{"public": "auth_only"}, "internal"},
		{map[string]string{"public": "false"}, "private"},
		{nil, "private"},
	}

	for _, tc := range cases {
		p := &project.Project{Metadata: tc.metadata}
		swagger := NewProject(p).ToSwagger()
		assert.Equal(t, tc.want, swagger.Visibility)
	}
}
