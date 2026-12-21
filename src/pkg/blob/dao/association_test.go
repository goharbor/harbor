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

package dao

import (
	"context"
	"errors"
	"fmt"
	"testing"

	beegoorm "github.com/beego/beego/v2/client/orm"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/pkg/blob/models"
)

type associationQueryExecutor struct {
	beegoorm.QueryExecutor
	queryRows func(...any) (int64, error)
}

func (o *associationQueryExecutor) Raw(_ string, _ ...any) beegoorm.RawSeter {
	return &associationRawSeter{queryRows: o.queryRows}
}

type associationRawSeter struct {
	beegoorm.RawSeter
	queryRows func(...any) (int64, error)
}

func (r *associationRawSeter) QueryRows(containers ...any) (int64, error) {
	return r.queryRows(containers...)
}

func TestFindBlobsShouldUnassociatedWithProjectQueryError(t *testing.T) {
	// Use enough blobs for three batches, so an error must also stop further queries.
	blobs := make([]*models.Blob, 201)
	for i := range blobs {
		blobs[i] = &models.Blob{Digest: fmt.Sprintf("blob-%d", i)}
	}

	for _, failAt := range []int{1, 2} {
		t.Run(fmt.Sprintf("batch_%d", failAt), func(t *testing.T) {
			queryErr := errors.New("association query failed")
			calls := 0
			o := &associationQueryExecutor{queryRows: func(containers ...any) (int64, error) {
				calls++
				if calls == failAt {
					return 0, queryErr
				}
				*containers[0].(*[]string) = []string{blobs[0].Digest}
				return 1, nil
			}}

			results, err := New().FindBlobsShouldUnassociatedWithProject(orm.NewContext(context.Background(), o), 1, blobs)
			require.ErrorIs(t, err, queryErr)
			// GC must not receive partial results when a later batch cannot be checked.
			require.Nil(t, results)
			require.Equal(t, failAt, calls)
		})
	}
}

func TestFindBlobsShouldUnassociatedWithProjectMissingORM(t *testing.T) {
	results, err := New().FindBlobsShouldUnassociatedWithProject(context.Background(), 1, []*models.Blob{{Digest: "blob"}})
	require.Error(t, err)
	require.Nil(t, results)
}
