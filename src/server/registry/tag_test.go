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

package registry

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/goharbor/harbor/src/controller/repository"
	"github.com/goharbor/harbor/src/controller/tag"
	"github.com/goharbor/harbor/src/pkg/repository/model"
	repotesting "github.com/goharbor/harbor/src/testing/controller/repository"
	tagtesting "github.com/goharbor/harbor/src/testing/controller/tag"
	"github.com/goharbor/harbor/src/testing/mock"
)

type tagTestSuite struct {
	suite.Suite
	originalRepoCtl repository.Controller
	repoCtl         *repotesting.Controller
	originalTagCtl  tag.Controller
	tagCtl          *tagtesting.FakeController
}

func (c *tagTestSuite) SetupSuite() {
	c.originalRepoCtl = repository.Ctl
	c.originalTagCtl = tag.Ctl
}

func (c *tagTestSuite) SetupTest() {
	c.repoCtl = &repotesting.Controller{}
	repository.Ctl = c.repoCtl
	c.tagCtl = &tagtesting.FakeController{}
	tag.Ctl = c.tagCtl
}

func (c *tagTestSuite) TearDownTest() {
}

func (c *tagTestSuite) TearDownSuite() {
	repository.Ctl = c.originalRepoCtl
	tag.Ctl = c.originalTagCtl
}

func (c *tagTestSuite) listTags(url string) (*httptest.ResponseRecorder, []string) {
	mock.OnAnything(c.repoCtl, "GetByName").Return(&model.RepoRecord{
		RepositoryID: 1,
		Name:         "library/hello-world",
	}, nil)
	req := httptest.NewRequest(http.MethodGet, url, nil)
	w := httptest.NewRecorder()
	newTagHandler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		return w, nil
	}
	var body struct {
		Name string   `json:"name"`
		Tags []string `json:"tags"`
	}
	c.Require().Nil(json.NewDecoder(w.Body).Decode(&body))
	return w, body.Tags
}

func (c *tagTestSuite) TestListTag() {
	c.tagCtl.On("ListNames", int64(1), "", 0).Return([]string{"v1", "v2"}, nil)
	w, tags := c.listTags("/v2/library/hello-world/tags/list")
	c.Equal(http.StatusOK, w.Code)
	c.Equal([]string{"v1", "v2"}, tags)
	c.Empty(w.Header().Get("Link"))
	c.tagCtl.AssertExpectations(c.T())
}

// the handler asks for one name more than "n" to know whether another page exists
func (c *tagTestSuite) TestListTagPagination1() {
	c.tagCtl.On("ListNames", int64(1), "", 2).Return([]string{"v1", "v2"}, nil)
	w, tags := c.listTags("/v2/library/hello-world/tags/list?n=1")
	c.Equal(http.StatusOK, w.Code)
	c.Equal([]string{"v1"}, tags)
	c.Equal(`</v2/library/hello-world/tags/list?last=v1&n=1>; rel="next"`, w.Header().Get("Link"))
	c.tagCtl.AssertExpectations(c.T())
}

func (c *tagTestSuite) TestListTagPagination2() {
	c.tagCtl.On("ListNames", int64(1), "", 4).Return([]string{"v1", "v2"}, nil)
	w, tags := c.listTags("/v2/library/hello-world/tags/list?n=3")
	c.Equal(http.StatusOK, w.Code)
	c.Equal([]string{"v1", "v2"}, tags)
	c.Empty(w.Header().Get("Link"))
	c.tagCtl.AssertExpectations(c.T())
}

func (c *tagTestSuite) TestListTagPagination3() {
	c.tagCtl.On("ListNames", int64(1), "v1", 2).Return([]string{"v2"}, nil)
	w, tags := c.listTags("/v2/library/hello-world/tags/list?last=v1&n=1")
	c.Equal(http.StatusOK, w.Code)
	c.Equal([]string{"v2"}, tags)
	c.Empty(w.Header().Get("Link"))
	c.tagCtl.AssertExpectations(c.T())
}

// exactly "n" names left: no "Link" header, so the client doesn't request an empty page
func (c *tagTestSuite) TestListTagPaginationLastPageFull() {
	c.tagCtl.On("ListNames", int64(1), "v1", 3).Return([]string{"v2", "v3"}, nil)
	w, tags := c.listTags("/v2/library/hello-world/tags/list?last=v1&n=2")
	c.Equal(http.StatusOK, w.Code)
	c.Equal([]string{"v2", "v3"}, tags)
	c.Empty(w.Header().Get("Link"))
	c.tagCtl.AssertExpectations(c.T())
}

func (c *tagTestSuite) TestListTagZero() {
	w, tags := c.listTags("/v2/library/hello-world/tags/list?n=0")
	c.Equal(http.StatusOK, w.Code)
	c.Empty(tags)
	c.tagCtl.AssertNotCalled(c.T(), "ListNames", mock.Anything, mock.Anything, mock.Anything)
}

func (c *tagTestSuite) TestListTagPaginationMiddlePage() {
	c.tagCtl.On("ListNames", int64(1), "v1", 2).Return([]string{"v2", "v3"}, nil)
	w, tags := c.listTags("/v2/library/hello-world/tags/list?last=v1&n=1")
	c.Equal(http.StatusOK, w.Code)
	c.Equal([]string{"v2"}, tags)
	c.Equal(`</v2/library/hello-world/tags/list?last=v2&n=1>; rel="next"`, w.Header().Get("Link"))
	c.tagCtl.AssertExpectations(c.T())
}

func (c *tagTestSuite) TestListTagInvalidParameters() {
	for _, query := range []string{"n=-1", "n=abc", "last=%FF", "last=a%00b"} {
		w, _ := c.listTags("/v2/library/hello-world/tags/list?" + query)
		c.Equal(http.StatusBadRequest, w.Code, query)
	}
	c.tagCtl.AssertNotCalled(c.T(), "ListNames", mock.Anything, mock.Anything, mock.Anything)
}

func (c *tagTestSuite) TestListTagError() {
	c.tagCtl.On("ListNames", int64(1), "", 0).Return(nil, errors.New("db down"))
	w, _ := c.listTags("/v2/library/hello-world/tags/list")
	c.Equal(http.StatusInternalServerError, w.Code)
}

func TestTagTestSuite(t *testing.T) {
	suite.Run(t, &tagTestSuite{})
}
