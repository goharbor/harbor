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
	"encoding/json"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	beego_orm "github.com/beego/beego/v2/client/orm"

	"github.com/goharbor/harbor/src/common/utils"
	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/q"
)

func init() {
	beego_orm.RegisterModel(&Policy{})
}

const (
	// TriggerTypeManual means the policy only runs when it is executed explicitly.
	TriggerTypeManual = "manual"
	// TriggerTypeScheduled means the policy runs on its cron schedule.
	TriggerTypeScheduled = "scheduled"

	// MaxNameLength is the maximum length of a policy name.
	MaxNameLength = 255
	// MaxProjectIDs is the maximum number of projects a policy can reference.
	MaxProjectIDs = 100
	// MaxLabelIDs is the maximum number of labels a policy can reference.
	MaxLabelIDs = 20
	// MaxDays is the maximum value of the pushed/pulled within N days filters.
	MaxDays = 3650
	// MaxPatternLength is the maximum length of the repository and tag patterns.
	MaxPatternLength = 255

	// the sizes of the database columns that hold the encoded filters and trigger
	filtersColumnSize = 4096
	triggerColumnSize = 1024
)

// Filters selects the artifacts a scan policy scans. All filters are optional
// and combined with AND. A nil or empty value means "no constraint".
type Filters struct {
	// ProjectIDs limits the scan to artifacts in any of these projects.
	ProjectIDs []int64 `json:"project_ids,omitempty"`
	// Repository is a doublestar pattern matched against the repository name
	// without the project prefix, e.g. "team-a/**".
	Repository string `json:"repository,omitempty"`
	// Tag is a doublestar pattern; an artifact matches when any of its tags
	// matches. Untagged artifacts never match when it is set.
	Tag string `json:"tag,omitempty"`
	// LabelIDs limits the scan to artifacts that have all of these labels.
	LabelIDs []int64 `json:"label_ids,omitempty"`
	// PushedWithinDays limits the scan to artifacts pushed within the last N days.
	PushedWithinDays int `json:"pushed_within_days,omitempty"`
	// PulledWithinDays limits the scan to artifacts pulled within the last N days.
	PulledWithinDays int `json:"pulled_within_days,omitempty"`
}

// Trigger defines when a scan policy runs.
type Trigger struct {
	// Type is either TriggerTypeManual or TriggerTypeScheduled.
	Type string `json:"type"`
	// Cron is required when Type is TriggerTypeScheduled.
	Cron string `json:"cron,omitempty"`
}

// Policy is a system-level scan policy.
type Policy struct {
	ID          int64    `orm:"pk;auto;column(id)" json:"id"`
	Name        string   `orm:"column(name)" json:"name"`
	Description string   `orm:"column(description)" json:"description"`
	Enabled     bool     `orm:"column(enabled)" json:"enabled"`
	Filters     *Filters `orm:"-" json:"filters"`
	// FiltersStr is the JSON encoded Filters stored in the database.
	FiltersStr string   `orm:"column(filters)" json:"-"`
	Trigger    *Trigger `orm:"-" json:"trigger"`
	// TriggerStr is the JSON encoded Trigger stored in the database.
	TriggerStr   string    `orm:"column(trigger)" json:"-"`
	Creator      string    `orm:"column(creator)" json:"creator"`
	CreationTime time.Time `orm:"column(creation_time);auto_now_add" json:"creation_time"`
	UpdateTime   time.Time `orm:"column(update_time);auto_now" json:"update_time"`
}

// TableName specifies the table name of the scan policy.
func (p *Policy) TableName() string {
	return "scan_policy"
}

// GetDefaultSorts specifies the default sorts.
func (p *Policy) GetDefaultSorts() []*q.Sort {
	return []*q.Sort{
		{Key: "CreationTime", DESC: true},
		{Key: "ID", DESC: true},
	}
}

// IsScheduled returns whether the policy should be registered with the scheduler.
func (p *Policy) IsScheduled() bool {
	return p.Enabled && p.Trigger != nil && p.Trigger.Type == TriggerTypeScheduled
}

// Validate checks the policy and returns a bad request error describing the first problem found.
func (p *Policy) Validate() error {
	if len(strings.TrimSpace(p.Name)) == 0 {
		return badRequest("the name of the scan policy is required")
	}
	if utf8.RuneCountInString(p.Name) > MaxNameLength {
		return badRequest("the name of the scan policy cannot be longer than %d characters", MaxNameLength)
	}
	if err := p.Filters.validate(); err != nil {
		return err
	}
	if err := p.Trigger.validate(); err != nil {
		return err
	}
	// the limits above keep the encoded values within their columns; check the
	// result anyway, so an oversized value is refused instead of failing the insert
	if err := p.Encode(); err != nil {
		return err
	}
	if utf8.RuneCountInString(p.FiltersStr) > filtersColumnSize {
		return badRequest("the filters of the scan policy are too long")
	}
	if utf8.RuneCountInString(p.TriggerStr) > triggerColumnSize {
		return badRequest("the trigger of the scan policy is too long")
	}
	return nil
}

func (f *Filters) validate() error {
	if f == nil {
		return nil
	}
	if len(f.ProjectIDs) > MaxProjectIDs {
		return badRequest("a scan policy can reference at most %d projects", MaxProjectIDs)
	}
	if len(f.LabelIDs) > MaxLabelIDs {
		return badRequest("a scan policy can reference at most %d labels", MaxLabelIDs)
	}
	for _, id := range f.ProjectIDs {
		if id <= 0 {
			return badRequest("invalid project id %d", id)
		}
	}
	for _, id := range f.LabelIDs {
		if id <= 0 {
			return badRequest("invalid label id %d", id)
		}
	}
	if f.PushedWithinDays < 0 || f.PushedWithinDays > MaxDays {
		return badRequest("pushed_within_days must be between 0 and %d", MaxDays)
	}
	if f.PulledWithinDays < 0 || f.PulledWithinDays > MaxDays {
		return badRequest("pulled_within_days must be between 0 and %d", MaxDays)
	}
	if utf8.RuneCountInString(f.Repository) > MaxPatternLength {
		return badRequest("the repository pattern cannot be longer than %d characters", MaxPatternLength)
	}
	if utf8.RuneCountInString(f.Tag) > MaxPatternLength {
		return badRequest("the tag pattern cannot be longer than %d characters", MaxPatternLength)
	}
	if err := validatePattern(f.Repository); err != nil {
		return badRequest("invalid repository pattern %q: %v", f.Repository, err)
	}
	if err := validatePattern(f.Tag); err != nil {
		return badRequest("invalid tag pattern %q: %v", f.Tag, err)
	}
	return nil
}

func (t *Trigger) validate() error {
	if t == nil {
		return badRequest("the trigger of the scan policy is required")
	}
	switch t.Type {
	case TriggerTypeManual:
		return nil
	case TriggerTypeScheduled:
		if err := utils.ValidateCronString(t.Cron); err != nil {
			return badRequest("invalid cron %q for the scheduled scan policy: %v", t.Cron, err)
		}
		return nil
	default:
		return badRequest("invalid trigger type %q, supported types: %s, %s", t.Type, TriggerTypeManual, TriggerTypeScheduled)
	}
}

// validatePattern checks the syntax of a doublestar pattern. doublestar v1 has no
// validation API, so every path segment except "**" is checked with path.Match,
// which reports a malformed pattern even when the name does not match.
func validatePattern(pattern string) error {
	for _, segment := range strings.Split(pattern, "/") {
		if segment == "**" {
			continue
		}
		if _, err := path.Match(segment, ""); err != nil {
			return err
		}
	}
	return nil
}

// Encode serializes Filters and Trigger into their database columns.
func (p *Policy) Encode() error {
	filters := p.Filters
	if filters == nil {
		filters = &Filters{}
	}
	data, err := json.Marshal(filters)
	if err != nil {
		return err
	}
	p.FiltersStr = string(data)

	if p.Trigger != nil {
		data, err = json.Marshal(p.Trigger)
		if err != nil {
			return err
		}
		p.TriggerStr = string(data)
	}
	return nil
}

// Decode deserializes Filters and Trigger from their database columns.
func (p *Policy) Decode() error {
	p.Filters = &Filters{}
	if len(p.FiltersStr) > 0 {
		if err := json.Unmarshal([]byte(p.FiltersStr), p.Filters); err != nil {
			return errors.Wrapf(err, "failed to decode the filters of scan policy %d", p.ID)
		}
	}
	p.Trigger = nil
	if len(p.TriggerStr) > 0 {
		p.Trigger = &Trigger{}
		if err := json.Unmarshal([]byte(p.TriggerStr), p.Trigger); err != nil {
			return errors.Wrapf(err, "failed to decode the trigger of scan policy %d", p.ID)
		}
	}
	return nil
}

func badRequest(format string, args ...any) error {
	return errors.BadRequestError(nil).WithMessagef(format, args...)
}
