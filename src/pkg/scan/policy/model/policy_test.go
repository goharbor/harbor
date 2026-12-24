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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/errors"
)

func validPolicy() *Policy {
	return &Policy{
		Name:    "prod-weekly",
		Enabled: true,
		Filters: &Filters{ProjectIDs: []int64{1, 2}, Repository: "team-a/**", Tag: "release-*"},
		Trigger: &Trigger{Type: TriggerTypeScheduled, Cron: "0 0 2 * * 0"},
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(p *Policy)
		wantErr string
	}{
		{name: "valid scheduled", mutate: func(_ *Policy) {}},
		{name: "valid manual without filters", mutate: func(p *Policy) {
			p.Filters = nil
			p.Trigger = &Trigger{Type: TriggerTypeManual}
		}},
		{name: "empty name", mutate: func(p *Policy) { p.Name = "  " }, wantErr: "name"},
		{name: "name too long", mutate: func(p *Policy) { p.Name = strings.Repeat("a", MaxNameLength+1) }, wantErr: "longer"},
		{name: "multi-byte name at the limit", mutate: func(p *Policy) { p.Name = strings.Repeat("ệ", MaxNameLength) }},
		{name: "multi-byte name too long", mutate: func(p *Policy) { p.Name = strings.Repeat("ệ", MaxNameLength+1) }, wantErr: "longer"},
		{name: "repository pattern at the limit", mutate: func(p *Policy) { p.Filters.Repository = strings.Repeat("a", MaxPatternLength) }},
		{name: "repository pattern too long", mutate: func(p *Policy) { p.Filters.Repository = strings.Repeat("a", MaxPatternLength+1) }, wantErr: "repository pattern"},
		{name: "tag pattern too long", mutate: func(p *Policy) { p.Filters.Tag = strings.Repeat("a", MaxPatternLength+1) }, wantErr: "tag pattern"},
		{name: "largest filters fit their column", mutate: func(p *Policy) {
			p.Filters.ProjectIDs = make([]int64, MaxProjectIDs)
			for i := range p.Filters.ProjectIDs {
				p.Filters.ProjectIDs[i] = 1000000 + int64(i)
			}
			p.Filters.LabelIDs = make([]int64, MaxLabelIDs)
			for i := range p.Filters.LabelIDs {
				p.Filters.LabelIDs[i] = 1000000 + int64(i)
			}
			p.Filters.Repository = strings.Repeat("a", MaxPatternLength)
			p.Filters.Tag = strings.Repeat("a", MaxPatternLength)
		}},
		{name: "encoded filters too long", mutate: func(p *Policy) {
			p.Filters.ProjectIDs = make([]int64, MaxProjectIDs)
			for i := range p.Filters.ProjectIDs {
				p.Filters.ProjectIDs[i] = 1000000000000000000 + int64(i)
			}
			p.Filters.Repository = strings.Repeat("<", MaxPatternLength)
			p.Filters.Tag = strings.Repeat("<", MaxPatternLength)
		}, wantErr: "filters"},
		{name: "missing trigger", mutate: func(p *Policy) { p.Trigger = nil }, wantErr: "trigger"},
		{name: "unknown trigger type", mutate: func(p *Policy) { p.Trigger.Type = "event_based" }, wantErr: "trigger type"},
		{name: "scheduled without cron", mutate: func(p *Policy) { p.Trigger.Cron = "" }, wantErr: "cron"},
		{name: "cron with non-zero seconds", mutate: func(p *Policy) { p.Trigger.Cron = "5 0 2 * * 0" }, wantErr: "cron"},
		{name: "too many projects", mutate: func(p *Policy) { p.Filters.ProjectIDs = make([]int64, MaxProjectIDs+1) }, wantErr: "projects"},
		{name: "invalid project id", mutate: func(p *Policy) { p.Filters.ProjectIDs = []int64{0} }, wantErr: "project id"},
		{name: "too many labels", mutate: func(p *Policy) { p.Filters.LabelIDs = make([]int64, MaxLabelIDs+1) }, wantErr: "labels"},
		{name: "invalid label id", mutate: func(p *Policy) { p.Filters.LabelIDs = []int64{-1} }, wantErr: "label id"},
		{name: "negative pushed days", mutate: func(p *Policy) { p.Filters.PushedWithinDays = -1 }, wantErr: "pushed_within_days"},
		{name: "pulled days too large", mutate: func(p *Policy) { p.Filters.PulledWithinDays = MaxDays + 1 }, wantErr: "pulled_within_days"},
		{name: "malformed repository pattern", mutate: func(p *Policy) { p.Filters.Repository = "team-a/[" }, wantErr: "repository pattern"},
		{name: "malformed tag pattern", mutate: func(p *Policy) { p.Filters.Tag = "v1.[0-" }, wantErr: "tag pattern"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := validPolicy()
			c.mutate(p)
			err := p.Validate()
			if c.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.True(t, errors.IsErr(err, errors.BadRequestCode))
			assert.Contains(t, err.Error(), c.wantErr)
		})
	}
}

func TestEncodeDecode(t *testing.T) {
	p := validPolicy()
	require.NoError(t, p.Encode())
	assert.JSONEq(t, `{"project_ids":[1,2],"repository":"team-a/**","tag":"release-*"}`, p.FiltersStr)
	assert.JSONEq(t, `{"type":"scheduled","cron":"0 0 2 * * 0"}`, p.TriggerStr)

	decoded := &Policy{FiltersStr: p.FiltersStr, TriggerStr: p.TriggerStr}
	require.NoError(t, decoded.Decode())
	assert.Equal(t, p.Filters, decoded.Filters)
	assert.Equal(t, p.Trigger, decoded.Trigger)
}

func TestEncodeNilFiltersStoresEmptyObject(t *testing.T) {
	p := &Policy{Trigger: &Trigger{Type: TriggerTypeManual}}
	require.NoError(t, p.Encode())
	assert.Equal(t, "{}", p.FiltersStr)

	decoded := &Policy{FiltersStr: p.FiltersStr}
	require.NoError(t, decoded.Decode())
	assert.Equal(t, &Filters{}, decoded.Filters)
	assert.Nil(t, decoded.Trigger)
}

func TestDecodeInvalidJSON(t *testing.T) {
	assert.Error(t, (&Policy{FiltersStr: "{"}).Decode())
	assert.Error(t, (&Policy{TriggerStr: "["}).Decode())
}

func TestIsScheduled(t *testing.T) {
	p := validPolicy()
	assert.True(t, p.IsScheduled())
	p.Enabled = false
	assert.False(t, p.IsScheduled())
	p.Enabled = true
	p.Trigger.Type = TriggerTypeManual
	assert.False(t, p.IsScheduled())
	p.Trigger = nil
	assert.False(t, p.IsScheduled())
}
