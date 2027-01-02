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

	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/errors"
)

func TestFilterValidatePattern(t *testing.T) {
	tests := []struct {
		name    string
		filter  *Filter
		wantErr bool
	}{
		{
			name:    "valid name glob",
			filter:  &Filter{Type: FilterTypeName, Value: "library/**"},
			wantErr: false,
		},
		{
			name:    "valid tag glob",
			filter:  &Filter{Type: FilterTypeTag, Value: "v1.*", Decoration: Matches},
			wantErr: false,
		},
		{
			name:    "empty name pattern",
			filter:  &Filter{Type: FilterTypeName, Value: ""},
			wantErr: false,
		},
		{
			name:    "unclosed brace in name filter",
			filter:  &Filter{Type: FilterTypeName, Value: "{library,other"},
			wantErr: true,
		},
		{
			name:    "unclosed bracket in name filter",
			filter:  &Filter{Type: FilterTypeName, Value: "library/["},
			wantErr: true,
		},
		{
			name:    "unclosed bracket in tag filter",
			filter:  &Filter{Type: FilterTypeTag, Value: "["},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.filter.Validate()
			if tt.wantErr {
				require.Error(t, err)
				require.True(t, errors.IsErr(err, errors.BadRequestCode))
			} else {
				require.NoError(t, err)
			}
		})
	}
}
