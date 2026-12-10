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
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/goharbor/harbor/src/controller/repository"
	"github.com/goharbor/harbor/src/controller/tag"
	"github.com/goharbor/harbor/src/lib/errors"
	lib_http "github.com/goharbor/harbor/src/lib/http"
	"github.com/goharbor/harbor/src/server/registry/util"
	"github.com/goharbor/harbor/src/server/router"
)

func newTagHandler() http.Handler {
	return &tagHandler{
		repoCtl: repository.Ctl,
		tagCtl:  tag.Ctl,
	}
}

type tagHandler struct {
	repoCtl repository.Controller
	tagCtl  tag.Controller
}

// get return the list of tags

// Content-Type: application/json
// Link: <<url>?n=<n from the request>&last=<last tag value from previous response>>; rel="next"
//
//	{
//	   "name": "<name>",
//	   "tags": [
//	     "<tag>",
//	     ...
//	   ]
//	}
func (t *tagHandler) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	n, last, err := util.ParseNAndLastParameters(req)
	if err != nil {
		lib_http.SendError(w, err)
		return
	}
	// the database rejects such bytes in a text parameter, and no tag name contains them
	if !utf8.ValidString(last) || strings.ContainsRune(last, 0) {
		lib_http.SendError(w, errors.New(nil).WithCode(errors.BadRequestCode).WithMessage("the last must be a valid UTF-8 string without NUL"))
		return
	}

	if n != nil && *n == 0 {
		util.SendListTagsResponse(w, req, nil)
		return
	}

	repositoryName := router.Param(req.Context(), ":splat")
	repository, err := t.repoCtl.GetByName(req.Context(), repositoryName)
	if err != nil {
		lib_http.SendError(w, err)
		return
	}

	// one name more than requested tells SendListTagsResponse whether to add the "Link" header
	limit := 0
	if n != nil {
		limit = *n + 1
	}
	tagNames, err := t.tagCtl.ListNames(req.Context(), repository.RepositoryID, last, limit)
	if err != nil {
		lib_http.SendError(w, err)
		return
	}

	util.SendListTagsResponse(w, req, tagNames)
}
