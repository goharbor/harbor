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
	"path"

	"github.com/bmatcuk/doublestar"

	"github.com/goharbor/harbor/src/lib/errors"
)

// const definition
const (
	FilterTypeResource = "resource"
	FilterTypeName     = "name"
	FilterTypeTag      = "tag"
	FilterTypeLabel    = "label"

	TriggerTypeManual     = "manual"
	TriggerTypeScheduled  = "scheduled"
	TriggerTypeEventBased = "event_based"

	// Matches [pattern] for tag (default)
	Matches = "matches"
	// Excludes [pattern] for tag
	Excludes = "excludes"
)

// Filter holds the info of the filter
type Filter struct {
	Type       string `json:"type"`
	Value      any    `json:"value"`
	Decoration string `json:"decoration,omitempty"`
}

func (f *Filter) Validate() error {
	switch f.Type {
	case FilterTypeResource, FilterTypeName, FilterTypeTag:
		value, ok := f.Value.(string)
		if !ok {
			return errors.New(nil).WithCode(errors.BadRequestCode).
				WithMessage("the type of filter value isn't string")
		}
		if f.Type == FilterTypeResource {
			rt := value
			if !(rt == ResourceTypeArtifact || rt == ResourceTypeImage) {
				return errors.New(nil).WithCode(errors.BadRequestCode).
					WithMessagef("invalid resource filter: %s", value)
			}
		}
		if f.Type == FilterTypeName || f.Type == FilterTypeResource {
			if f.Decoration != "" {
				return errors.New(nil).WithCode(errors.BadRequestCode).
					WithMessage("only tag and label filter support decoration")
			}
		}
		if (f.Type == FilterTypeName || f.Type == FilterTypeTag) && value != "" {
			if err := validateGlobPattern(value); err != nil {
				return errors.New(err).WithCode(errors.BadRequestCode).
					WithMessagef("invalid %s filter pattern %q: %v", f.Type, value, err)
			}
		}
	case FilterTypeLabel:
		labels, ok := f.Value.([]any)
		if !ok {
			return errors.New(nil).WithCode(errors.BadRequestCode).
				WithMessage("the type of label filter value isn't string slice")
		}
		for _, label := range labels {
			_, ok := label.(string)
			if !ok {
				return errors.New(nil).WithCode(errors.BadRequestCode).
					WithMessage("the type of label filter value isn't string slice")
			}
		}
	default:
		return errors.New(nil).WithCode(errors.BadRequestCode).
			WithMessage("invalid filter type")
	}

	if f.Decoration != "" && f.Decoration != Matches && f.Decoration != Excludes {
		return errors.New(nil).WithCode(errors.BadRequestCode).
			WithMessagef("invalid filter decoration, :%s", f.Decoration)
	}

	return nil
}

// Trigger holds info for a trigger
type Trigger struct {
	Type     string           `json:"type"`
	Settings *TriggerSettings `json:"trigger_settings"`
}

// TriggerSettings is the setting about the trigger
type TriggerSettings struct {
	Cron string `json:"cron"`
}

func validateGlobPattern(pattern string) error {
	if _, err := doublestar.Match(pattern, ""); err != nil {
		return err
	}
	if _, err := path.Match(pattern, ""); err != nil {
		return err
	}
	return nil
}
