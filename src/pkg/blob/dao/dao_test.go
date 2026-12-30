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
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/lib/errors"
	"github.com/goharbor/harbor/src/lib/orm"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/blob/models"
	htesting "github.com/goharbor/harbor/src/testing"
)

type DaoTestSuite struct {
	htesting.Suite
	dao DAO
}

func (suite *DaoTestSuite) SetupSuite() {
	suite.Suite.SetupSuite()
	suite.Suite.ClearTables = []string{"blob", "artifact_blob", "project_blob"}
	suite.dao = New()
}

func (suite *DaoTestSuite) TestCreateArtifactAndBlob() {
	ctx := suite.Context()

	artifactDigest := suite.DigestString()
	blobDigest := suite.DigestString()

	_, err := suite.dao.CreateArtifactAndBlob(ctx, artifactDigest, blobDigest)
	suite.Nil(err)

	_, err = suite.dao.CreateArtifactAndBlob(ctx, artifactDigest, blobDigest)
	suite.Nil(err)
}

func (suite *DaoTestSuite) TestGetArtifactAndBlob() {
	ctx := suite.Context()

	artifactDigest := suite.DigestString()
	blobDigest := suite.DigestString()

	md, err := suite.dao.GetArtifactAndBlob(ctx, artifactDigest, blobDigest)
	suite.IsNotFoundErr(err)
	suite.Nil(md)

	_, err = suite.dao.CreateArtifactAndBlob(ctx, artifactDigest, blobDigest)
	suite.Nil(err)

	md, err = suite.dao.GetArtifactAndBlob(ctx, artifactDigest, blobDigest)
	if suite.Nil(err) {
		suite.Equal(artifactDigest, md.DigestAF)
		suite.Equal(blobDigest, md.DigestBlob)
	}
}

func (suite *DaoTestSuite) TestDeleteArtifactAndBlobByArtifact() {
	ctx := suite.Context()

	artifactDigest := suite.DigestString()
	blobDigest1 := suite.DigestString()
	blobDigest2 := suite.DigestString()

	_, err := suite.dao.CreateArtifactAndBlob(ctx, artifactDigest, blobDigest1)
	suite.Nil(err)

	_, err = suite.dao.CreateArtifactAndBlob(ctx, artifactDigest, blobDigest2)
	suite.Nil(err)

	digests, err := suite.dao.GetAssociatedBlobDigestsForArtifact(ctx, artifactDigest)
	suite.Nil(err)
	suite.Len(digests, 2)

	suite.Nil(suite.dao.DeleteArtifactAndBlobByArtifact(ctx, artifactDigest))

	digests, err = suite.dao.GetAssociatedBlobDigestsForArtifact(ctx, artifactDigest)
	suite.Nil(err)
	suite.Len(digests, 0)
}

func (suite *DaoTestSuite) TestGetAssociatedBlobDigestsForArtifact() {

}

func (suite *DaoTestSuite) TestCreateBlob() {
	ctx := suite.Context()

	digest := suite.DigestString()

	_, err := suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
	suite.Nil(err)

	_, err = suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
	suite.Nil(err)
}

func (suite *DaoTestSuite) TestGetBlobByDigest() {
	ctx := suite.Context()

	digest := suite.DigestString()

	blob, err := suite.dao.GetBlobByDigest(ctx, digest)
	suite.IsNotFoundErr(err)
	suite.Nil(blob)

	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})

	blob, err = suite.dao.GetBlobByDigest(ctx, digest)
	if suite.Nil(err) {
		suite.Equal(digest, blob.Digest)
		suite.Equal(models.StatusNone, blob.Status)
	}
}

func (suite *DaoTestSuite) TestUpdateBlob() {
	ctx := suite.Context()

	digest := suite.DigestString()

	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
	blob, err := suite.dao.GetBlobByDigest(ctx, digest)
	if suite.Nil(err) {
		suite.Equal(int64(0), blob.Size)
	}

	blob.Size = 100
	if suite.Nil(suite.dao.UpdateBlob(ctx, blob)) {
		blob, err := suite.dao.GetBlobByDigest(ctx, digest)
		if suite.Nil(err) {
			suite.Equal(int64(100), blob.Size)
			suite.Equal(int64(0), blob.Version)
		}
	}

	blob.Status = "deleting"
	suite.Nil(suite.dao.UpdateBlob(ctx, blob), "cannot be updated.")
	blob, err = suite.dao.GetBlobByDigest(ctx, digest)
	if suite.Nil(err) {
		suite.Equal(int64(0), blob.Version)
		suite.Equal(models.StatusNone, blob.Status)
	}
}

func (suite *DaoTestSuite) TestUpdateBlobStatus() {
	ctx := suite.Context()

	digest := suite.DigestString()

	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
	blob, err := suite.dao.GetBlobByDigest(ctx, digest)
	if suite.Nil(err) {
		suite.Equal(int64(0), blob.Size)
	}

	// StatusNone cannot be updated to StatusDeleting directly
	blob.Status = models.StatusDeleting
	count, err := suite.dao.UpdateBlobStatus(ctx, blob)
	suite.Nil(err)
	suite.Equal(int64(0), count)

	blob.Status = models.StatusDelete
	count, err = suite.dao.UpdateBlobStatus(ctx, blob)
	suite.Nil(err)
	suite.Equal(int64(1), count)

	blob.Status = models.StatusDeleting
	count, err = suite.dao.UpdateBlobStatus(ctx, blob)
	suite.Nil(err)
	suite.Equal(int64(1), count)

	blob.Status = models.StatusDeleteFailed
	count, err = suite.dao.UpdateBlobStatus(ctx, blob)
	suite.Nil(err)
	suite.Equal(int64(1), count)

	blob, err = suite.dao.GetBlobByDigest(ctx, digest)
	if suite.Nil(err) {
		suite.Equal(int64(3), blob.Version)
		suite.Equal(models.StatusDeleteFailed, blob.Status)
	}
}

func (suite *DaoTestSuite) TestListBlobs() {
	ctx := suite.Context()

	digest1 := suite.DigestString()
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest1})

	digest2 := suite.DigestString()
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest2})

	ol := q.OrList{
		Values: []any{
			digest1,
		},
	}
	blobs, err := suite.dao.ListBlobs(ctx, q.New(q.KeyWords{"digest": &ol}))
	if suite.Nil(err) {
		suite.Len(blobs, 1)
	}

	ol = q.OrList{
		Values: []any{
			digest1,
			digest2,
		},
	}
	blobs, err = suite.dao.ListBlobs(ctx, q.New(q.KeyWords{"digest": &ol}))
	if suite.Nil(err) {
		suite.Len(blobs, 2)
	}

	rg := q.Range{
		Max: time.Now().Add(-time.Hour).Format(time.RFC3339),
	}
	blobs, err = suite.dao.ListBlobs(ctx, q.New(q.KeyWords{"update_time": &rg}))
	if suite.Nil(err) {
		suite.Len(blobs, 0)
	}

	digest3 := suite.DigestString()
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest3, UpdateTime: time.Now().Add(-time.Hour * 2)})
	blobs, err = suite.dao.ListBlobs(ctx, q.New(q.KeyWords{"update_time": &rg}))
	if suite.Nil(err) {
		suite.Len(blobs, 1)
	}

}

func (suite *DaoTestSuite) TestListBlobsAssociatedWithArtifact() {

}

func (suite *DaoTestSuite) TestSumBlobsSize() {
	ctx := suite.Context()

	size1, err := suite.dao.SumBlobsSize(ctx, true)
	suite.Nil(err)

	digest1 := suite.DigestString()
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest1, Size: 999})

	size2, err := suite.dao.SumBlobsSize(ctx, true)
	suite.Nil(err)

	suite.Equal(int64(999), size2-size1)
}

func (suite *DaoTestSuite) TestFindBlobsShouldUnassociatedWithProject() {
	ctx := suite.Context()

	suite.WithProject(func(projectID int64, projectName string) {
		artifact1 := suite.DigestString()
		artifact2 := suite.DigestString()

		sql := `INSERT INTO artifact ("type", media_type, manifest_media_type, digest, project_id, repository_id, repository_name, artifact_type) VALUES ('image', 'media_type', 'manifest_media_type', ?, ?, ?, 'library/hello-world', 'artifact_type')`
		suite.ExecSQL(sql, artifact1, projectID, 10)
		suite.ExecSQL(sql, artifact2, projectID, 10)

		defer suite.ExecSQL(`DELETE FROM artifact WHERE project_id = ?`, projectID)

		digest1 := suite.DigestString()
		digest2 := suite.DigestString()
		digest3 := suite.DigestString()
		digest4 := suite.DigestString()
		digest5 := suite.DigestString()

		var ol q.OrList
		blobDigests := []string{digest1, digest2, digest3, digest4, digest5}
		for _, digest := range blobDigests {
			blobID, err := suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
			if suite.Nil(err) {
				suite.dao.CreateProjectBlob(ctx, projectID, blobID)
			}
			ol.Values = append(ol.Values, digest)
		}

		blobs, err := suite.dao.ListBlobs(ctx, q.New(q.KeyWords{"digest": &ol}))
		suite.Nil(err)
		suite.Len(blobs, 5)

		for _, digest := range []string{digest1, digest2, digest3} {
			suite.dao.CreateArtifactAndBlob(ctx, artifact1, digest)
		}

		for _, digest := range blobDigests {
			suite.dao.CreateArtifactAndBlob(ctx, artifact2, digest)
		}

		{
			results, err := suite.dao.FindBlobsShouldUnassociatedWithProject(ctx, projectID, blobs)
			suite.Nil(err)
			suite.Len(results, 0)
		}

		suite.ExecSQL(`DELETE FROM artifact WHERE digest = ?`, artifact2)

		{
			results, err := suite.dao.FindBlobsShouldUnassociatedWithProject(ctx, projectID, blobs)
			suite.Nil(err)
			if suite.Len(results, 2) {
				suite.Contains([]string{results[0].Digest, results[1].Digest}, digest4)
				suite.Contains([]string{results[0].Digest, results[1].Digest}, digest5)
			}

		}
	})

}

func (suite *DaoTestSuite) TestFindBlobsShouldUnassociatedWithProjectBatching() {
	ctx := suite.Context()

	suite.WithProject(func(projectID int64, projectName string) {
		artifact := suite.DigestString()
		sql := `INSERT INTO artifact ("type", media_type, manifest_media_type, digest, project_id, repository_id, repository_name, artifact_type) VALUES ('image', 'media_type', 'manifest_media_type', ?, ?, ?, 'library/hello-world', 'artifact_type')`
		suite.ExecSQL(sql, artifact, projectID, 10)
		defer suite.ExecSQL(`DELETE FROM artifact WHERE project_id = ?`, projectID)

		// Create blobs with a mix of associated and unassociated.
		// Exceed PostgreSQL's first five custom plans, with a partial final batch.
		const total = 605
		const associated = 101
		var ol q.OrList
		var unassociated []string
		for i := 0; i < total; i++ {
			digest := suite.DigestString()
			blobID, err := suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
			if suite.Nil(err) {
				suite.dao.CreateProjectBlob(ctx, projectID, blobID)
			}
			if i < associated {
				suite.dao.CreateArtifactAndBlob(ctx, artifact, digest)
			} else {
				unassociated = append(unassociated, digest)
			}
			ol.Values = append(ol.Values, digest)
		}

		blobs, err := suite.dao.ListBlobs(ctx, q.New(q.KeyWords{"digest": &ol}))
		suite.Nil(err)
		suite.Len(blobs, total)

		results, err := suite.dao.FindBlobsShouldUnassociatedWithProject(ctx, projectID, blobs)
		suite.Nil(err)
		suite.Len(results, total-associated)
		var resultDigests []string
		for _, blob := range results {
			resultDigests = append(resultDigests, blob.Digest)
		}
		suite.ElementsMatch(unassociated, resultDigests)
	})
}

func (suite *DaoTestSuite) TestFindBlobsShouldUnassociatedWithProjectCustomPlans() {
	// Pin a connection so prepared-statement counters are comparable. Start with
	// forced generic plans to make this regression independent of planner costs.
	err := orm.WithTransaction(func(ctx context.Context) error {
		o, err := orm.FromContext(ctx)
		if err != nil {
			return err
		}
		_, err = o.Raw("SET LOCAL plan_cache_mode = force_generic_plan").Exec()
		if err != nil {
			return err
		}
		const counters = `SELECT COALESCE(SUM(custom_plans), 0)::bigint,
    COALESCE(SUM(generic_plans), 0)::bigint
    FROM pg_prepared_statements
    WHERE statement LIKE 'SELECT $1::text AS digest_blob WHERE EXISTS (%'`
		var customBefore, genericBefore int64
		err = o.Raw(counters).QueryRow(&customBefore, &genericBefore)
		if err != nil {
			return err
		}

		// Six full batches share the same SQL; the final batch has a different size.
		blobs := make([]*models.Blob, 605)
		for i := range blobs {
			blobs[i] = &models.Blob{Digest: suite.DigestString()}
		}
		results, err := suite.dao.FindBlobsShouldUnassociatedWithProject(ctx, -1, blobs)
		if err != nil {
			return err
		}
		suite.Equal(blobs, results)

		var customAfter, genericAfter int64
		err = o.Raw(counters).QueryRow(&customAfter, &genericAfter)
		if err != nil {
			return err
		}
		suite.Equal(int64(7), customAfter-customBefore, "all batches must use custom plans")
		suite.Equal(genericBefore, genericAfter, "no batch should use a generic plan")
		return nil
	})(suite.Context())
	suite.Require().NoError(err)
}

func (suite *DaoTestSuite) TestFindBlobsShouldUnassociatedWithProjectScope() {
	ctx := suite.Context()
	suite.WithProject(func(projectID int64, _ string) {
		suite.WithProject(func(otherProjectID int64, _ string) {
			sharedArtifact := suite.DigestString()
			otherArtifact := suite.DigestString()
			sql := `INSERT INTO artifact ("type", media_type, manifest_media_type, digest, project_id, repository_id, repository_name, artifact_type) VALUES ('image', 'media_type', 'manifest_media_type', ?, ?, ?, 'library/hello-world', 'artifact_type')`
			suite.ExecSQL(sql, sharedArtifact, projectID, 10)
			suite.ExecSQL(sql, sharedArtifact, otherProjectID, 11)
			suite.ExecSQL(sql, otherArtifact, otherProjectID, 11)
			defer suite.ExecSQL(`DELETE FROM artifact WHERE project_id IN (?, ?)`, projectID, otherProjectID)

			shared := &models.Blob{Digest: suite.DigestString()}
			other := &models.Blob{Digest: suite.DigestString(), Size: 123}
			orphan := &models.Blob{Digest: suite.DigestString(), Size: 456}
			_, err := suite.dao.CreateArtifactAndBlob(ctx, sharedArtifact, shared.Digest)
			suite.Require().NoError(err)
			_, err = suite.dao.CreateArtifactAndBlob(ctx, otherArtifact, other.Digest)
			suite.Require().NoError(err)

			// References in another project must not keep a blob associated here.
			// Preserve input order, duplicate entries, and the original blob values.
			blobs := []*models.Blob{other, shared, orphan, other}
			results, err := suite.dao.FindBlobsShouldUnassociatedWithProject(ctx, projectID, blobs)
			suite.Require().NoError(err)
			suite.Equal([]*models.Blob{other, orphan, other}, results)

			// The same artifact digest can exist in multiple projects. Removing it
			// from this project must not count the other project's reference.
			suite.ExecSQL(`DELETE FROM artifact WHERE project_id = ?`, projectID)
			results, err = suite.dao.FindBlobsShouldUnassociatedWithProject(ctx, projectID, blobs)
			suite.Require().NoError(err)
			suite.Equal(blobs, results)
		})
	})
}

func (suite *DaoTestSuite) TestFindBlobsShouldUnassociatedWithProjectEmpty() {
	// Empty input must not require a database context.
	results, err := suite.dao.FindBlobsShouldUnassociatedWithProject(context.Background(), 1, nil)
	suite.NoError(err)
	suite.Nil(results)
}

func (suite *DaoTestSuite) TestCreateProjectBlob() {
	ctx := suite.Context()

	projectID := int64(1)
	blobID := int64(1000)

	_, err := suite.dao.CreateProjectBlob(ctx, projectID, blobID)
	suite.Nil(err)

	_, err = suite.dao.CreateProjectBlob(ctx, projectID, blobID)
	suite.Nil(err)
}

func (suite *DaoTestSuite) TestExistProjectBlob() {
	ctx := suite.Context()

	digest := suite.DigestString()

	projectID := int64(1)

	exist, err := suite.dao.ExistProjectBlob(ctx, projectID, digest)
	suite.Nil(err)
	suite.False(exist)

	blobID, err := suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
	suite.Nil(err)

	_, err = suite.dao.CreateProjectBlob(ctx, projectID, blobID)
	suite.Nil(err)

	exist, err = suite.dao.ExistProjectBlob(ctx, projectID, digest)
	suite.Nil(err)
	suite.True(exist)
}

func (suite *DaoTestSuite) TestDeleteProjectBlob() {
	ctx := suite.Context()

	digest := suite.DigestString()
	blobID, err := suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
	suite.Nil(err)

	projectID1 := int64(1)
	projectID2 := int64(2)
	projectID3 := int64(3)

	_, err = suite.dao.CreateProjectBlob(ctx, projectID1, blobID)
	suite.Nil(err)

	_, err = suite.dao.CreateProjectBlob(ctx, projectID2, blobID)
	suite.Nil(err)

	{
		exist, err := suite.dao.ExistProjectBlob(ctx, projectID1, digest)
		suite.Nil(err)
		suite.True(exist)
	}

	{
		exist, err := suite.dao.ExistProjectBlob(ctx, projectID2, digest)
		suite.Nil(err)
		suite.True(exist)
	}

	suite.Nil(suite.dao.DeleteProjectBlob(ctx, projectID3, blobID))

	{
		exist, err := suite.dao.ExistProjectBlob(ctx, projectID1, digest)
		suite.Nil(err)
		suite.True(exist)
	}

	{
		exist, err := suite.dao.ExistProjectBlob(ctx, projectID2, digest)
		suite.Nil(err)
		suite.True(exist)
	}

	suite.Nil(suite.dao.DeleteProjectBlob(ctx, projectID1, blobID))

	{
		exist, err := suite.dao.ExistProjectBlob(ctx, projectID1, digest)
		suite.Nil(err)
		suite.False(exist)
	}

	{
		exist, err := suite.dao.ExistProjectBlob(ctx, projectID2, digest)
		suite.Nil(err)
		suite.True(exist)
	}
}

func (suite *DaoTestSuite) TestDelete() {
	ctx := suite.Context()

	err := suite.dao.DeleteBlob(ctx, 100021)
	suite.Require().NotNil(err)
	suite.True(errors.IsErr(err, errors.NotFoundCode))

	digest := suite.DigestString()
	id, err := suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})
	suite.Nil(err)
	err = suite.dao.DeleteBlob(ctx, id)
	suite.Require().Nil(err)
}

func (suite *DaoTestSuite) TestGetBlobsNotRefedByProjectBlob() {
	ctx := suite.Context()

	blobs, err := suite.dao.GetBlobsNotRefedByProjectBlob(ctx, 0)
	suite.Require().Nil(err)
	beforeAdd := len(blobs)

	suite.dao.CreateBlob(ctx, &models.Blob{Digest: suite.DigestString()})
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: suite.DigestString()})
	digest := suite.DigestString()
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: digest})

	blob, err := suite.dao.GetBlobByDigest(ctx, digest)
	suite.Nil(err)

	projectID := int64(1)
	_, err = suite.dao.CreateProjectBlob(ctx, projectID, blob.ID)
	suite.Nil(err)

	blobs, err = suite.dao.GetBlobsNotRefedByProjectBlob(ctx, 0)
	suite.Require().Nil(err)
	suite.Require().Equal(2+beforeAdd, len(blobs))

	blobs, err = suite.dao.GetBlobsNotRefedByProjectBlob(ctx, 2)
	suite.Require().Nil(err)
	suite.Require().Equal(0, len(blobs))
}

func (suite *DaoTestSuite) GetBlobsByArtDigest() {
	ctx := suite.Context()
	afDigest := suite.DigestString()
	blobs, err := suite.dao.GetBlobsByArtDigest(ctx, afDigest)
	suite.Nil(err)
	suite.Require().Equal(0, len(blobs))

	suite.dao.CreateBlob(ctx, &models.Blob{Digest: afDigest})
	blobDigest1 := suite.DigestString()
	blobDigest2 := suite.DigestString()
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: blobDigest1})
	suite.dao.CreateBlob(ctx, &models.Blob{Digest: blobDigest2})

	_, err = suite.dao.CreateArtifactAndBlob(ctx, afDigest, afDigest)
	suite.Nil(err)
	_, err = suite.dao.CreateArtifactAndBlob(ctx, afDigest, blobDigest1)
	suite.Nil(err)
	_, err = suite.dao.CreateArtifactAndBlob(ctx, afDigest, blobDigest2)
	suite.Nil(err)

	blobs, err = suite.dao.GetBlobsByArtDigest(ctx, afDigest)
	suite.Nil(err)
	suite.Require().Equal(3, len(blobs))
}

func TestDaoTestSuite(t *testing.T) {
	suite.Run(t, &DaoTestSuite{})
}
