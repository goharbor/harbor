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
	"database/sql"
	"errors"
	"fmt"
	"testing"

	beegoorm "github.com/beego/beego/v2/client/orm"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/pkg/blob/models"
)

type associationQueryExecutor struct {
	beegoorm.Ormer
	tx        *associationTransaction
	queryRows func(...any) (int64, error)
}

func (o *associationQueryExecutor) Begin() (beegoorm.TxOrmer, error) {
	if o.tx == nil {
		o.tx = &associationTransaction{queryRows: o.queryRows}
	}
	return o.tx, nil
}

type associationTransaction struct {
	beegoorm.TxOrmer
	queryRows  func(...any) (int64, error)
	execErr    error
	commitErr  error
	committed  bool
	rolledBack bool
}

func (o *associationTransaction) Raw(_ string, _ ...any) beegoorm.RawSeter {
	return &associationRawSeter{queryRows: o.queryRows, execErr: o.execErr}
}
func (o *associationTransaction) Commit() error   { o.committed = true; return o.commitErr }
func (o *associationTransaction) Rollback() error { o.rolledBack = true; return nil }

type associationRawSeter struct {
	beegoorm.RawSeter
	execErr   error
	queryRows func(...any) (int64, error)
}

func (r *associationRawSeter) Exec() (sql.Result, error) { return nil, r.execErr }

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
			require.True(t, o.tx.rolledBack)
			require.False(t, o.tx.committed)
		})
	}
}

func TestFindBlobsShouldUnassociatedWithProjectMissingORM(t *testing.T) {
	results, err := New().FindBlobsShouldUnassociatedWithProject(context.Background(), 1, []*models.Blob{{Digest: "blob"}})
	require.Error(t, err)
	require.Nil(t, results)
}

func TestFindBlobsShouldUnassociatedWithProjectTransactionError(t *testing.T) {
	for _, stage := range []string{"setting", "commit"} {
		t.Run(stage, func(t *testing.T) {
			expected := errors.New(stage + " failed")
			calls := 0
			tx := &associationTransaction{queryRows: func(...any) (int64, error) { calls++; return 0, nil }}
			if stage == "setting" {
				tx.execErr = expected
			} else {
				tx.commitErr = expected
			}
			o := &associationQueryExecutor{tx: tx}
			results, err := New().FindBlobsShouldUnassociatedWithProject(orm.NewContext(context.Background(), o), 1, []*models.Blob{{Digest: "blob"}})
			require.ErrorIs(t, err, expected)
			require.Nil(t, results)
			if stage == "setting" {
				require.Zero(t, calls)
				require.True(t, tx.rolledBack)
				require.False(t, tx.committed)
			} else {
				require.Equal(t, 1, calls)
				require.True(t, tx.committed)
			}
		})
	}
}
