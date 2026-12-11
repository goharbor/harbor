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

package artifact

import (
	"context"

	"github.com/goharbor/harbor/src/lib/log"
	"github.com/goharbor/harbor/src/lib/q"
)

// Iterator returns the iterator to fetch all artifacts with query.
//
// Without caller-supplied sorting it pages by ID ("id > last ID ORDER BY id LIMIT n") instead of
// OFFSET: an OFFSET page costs more the further the walk gets, which on large registries crosses
// the PostgreSQL JIT thresholds and makes every backend keep the compiled code. Keyset pages also
// stay stable when artifacts are pushed or deleted during the walk.
func Iterator(ctx context.Context, chunkSize int, query *q.Query, option *Option) <-chan *Artifact {
	ch := make(chan *Artifact, chunkSize)

	go func() {
		defer close(ch)

		clone := q.MustClone(query)
		clone.PageSize = int64(chunkSize)
		// A caller's sort order cannot be resumed from an ID, keep OFFSET paging for it.
		keyset := len(clone.Sorts) == 0 && (query == nil || query.Sorting == "")
		if keyset {
			clone.PageNumber = 0
			clone.Sorts = []*q.Sort{q.NewSort("ID", false)}
		} else {
			clone.PageNumber = 1
		}

		for {
			artifacts, err := Ctl.List(ctx, clone, option)
			if err != nil {
				log.G(ctx).Errorf("list artifacts failed, error: %v", err)
				return
			}

			for _, artifact := range artifacts {
				select {
				case <-ctx.Done():
					log.G(ctx).Errorf("context done, list artifacts exited, error: %v", ctx.Err())
					return
				case ch <- artifact:
					continue
				}
			}

			if len(artifacts) < chunkSize {
				break
			}

			if keyset {
				clone.Keywords["id__gt"] = artifacts[len(artifacts)-1].ID
			} else {
				clone.PageNumber++
			}
		}
	}()

	return ch
}
