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

package util

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/docker/distribution/manifest/ocischema"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/goharbor/harbor/src/common/api"
	"github.com/goharbor/harbor/src/common/rbac"
	"github.com/goharbor/harbor/src/common/rbac/project"
	"github.com/goharbor/harbor/src/common/security"
	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/accessory"
	"github.com/goharbor/harbor/src/pkg/accessory/model"
	"github.com/goharbor/harbor/src/pkg/artifact"
	"github.com/goharbor/harbor/src/pkg/distribution"
	"github.com/goharbor/harbor/src/pkg/registry"
)

// ParseProjectName parse project name from v2 and v2.0 API URL path
func ParseProjectName(r *http.Request) string {
	path := path.Clean(r.URL.EscapedPath())

	var projectName string

	prefixes := []string{
		fmt.Sprintf("/api/%s/projects/", api.APIVersion), // v2.0 management APIs
	}

	for _, prefix := range prefixes {
		if after, ok := strings.CutPrefix(path, prefix); ok {
			parts := strings.Split(after, "/")
			if len(parts) > 0 {
				projectName = parts[0]
				break
			}
		}
	}

	if projectName == "" && strings.HasPrefix(path, "/v2/") {
		// v2 APIs
		projectName = distribution.ParseProjectName(path)
	}

	return projectName
}

// SkipPolicyChecking ...
func SkipPolicyChecking(r *http.Request, projectID int64, art *artifact.Artifact) (bool, error) {
	secCtx, ok := security.FromContext(r.Context())

	// Scanner pull is authorised by the scanner-pull RBAC action, which is carried in the
	// signed bearer token's scope and cannot be forged, so it may bypass the policy.
	//
	// The former cosign/notation exemptions here were gated on the request User-Agent, a
	// fully client-controlled string (CWE-807): any push-capable
	// principal could skip both the content-trust and the vulnerability-prevention policy by
	// sending "User-Agent: cosign". They have been removed. A genuinely signed artifact is
	// still recognised below by its actual signature accessory, not by any client header.
	// The pull-before-first-signature bootstrap for content-trust is preserved, opt-in only,
	// by the content-trust middleware via LegacySignerBootstrapPull.
	if ok && secCtx.Name() == "v2token" {
		if secCtx.Can(r.Context(), rbac.ActionScannerPull, project.NewNamespace(projectID).Resource(rbac.ResourceRepository)) {
			return true, nil
		}
	}

	// Only an OCI manifest with an OCI image config can be a legacy Cosign signature.
	runnable := art.IsRunnable()
	if runnable && (art.ManifestMediaType != v1.MediaTypeImageManifest || art.MediaType != v1.MediaTypeImageConfig) {
		return false, nil
	}

	accs, err := accessory.Mgr.List(r.Context(), q.New(q.KeyWords{"ArtifactID": art.ID}))
	if err != nil {
		return false, err
	}
	var hasCosign, hasNotation bool
	for _, acc := range accs {
		switch acc.GetData().Type {
		case model.TypeCosignSignature:
			hasCosign = true
		case model.TypeNotationSignature:
			hasNotation = true
		}
	}

	// The accessory record is enough for a non-runnable signature.
	if !runnable {
		return hasCosign || hasNotation, nil
	}
	// Legacy Cosign signatures look like OCI images, so check the manifest itself.
	if hasCosign {
		return isLegacyCosignManifest(art)
	}
	return false, nil
}

func isLegacyCosignManifest(art *artifact.Artifact) (bool, error) {
	manifest, _, err := registry.Cli.PullManifest(art.RepositoryName, art.Digest, v1.MediaTypeImageManifest)
	if err != nil {
		return false, err
	}
	ociManifest, ok := manifest.(*ocischema.DeserializedManifest)
	if !ok || ociManifest.Config.MediaType != v1.MediaTypeImageConfig || len(ociManifest.Layers) == 0 {
		return false, nil
	}
	for _, layer := range ociManifest.Layers {
		if layer.MediaType != model.MediaTypeCosignSignatureLayer {
			return false, nil
		}
	}
	return true, nil
}

// LegacySignerPullEnabled reports whether the legacy User-Agent-based signer-pull
// exemption for the content-trust policy is enabled.
//
// Unset or empty defaults to true to avoid breaking existing cosign and notation
// signing workflows on upgrade (where signing clients must pull the unsigned manifest
// to compute the first signature). Operators can set CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED=false
// to strictly enforce content-trust on all manifest pulls; a malformed value fails closed.
// It never affects the vulnerability-prevention policy.
func LegacySignerPullEnabled() bool {
	val := strings.TrimSpace(os.Getenv("CONTENT_TRUST_LEGACY_SIGNER_PULL_ENABLED"))
	if val == "" {
		return true
	}
	enabled, err := strconv.ParseBool(val)
	return err == nil && enabled
}

// LegacySignerBootstrapPull reports whether the request looks like a push-capable signing
// client fetching a subject manifest before pushing its first signature. The decision
// includes the client-supplied User-Agent and is therefore spoofable, so callers must gate
// it behind LegacySignerPullEnabled and must never use it for the vulnerability-prevention
// policy.
func LegacySignerBootstrapPull(r *http.Request, projectID int64) bool {
	secCtx, ok := security.FromContext(r.Context())
	if !ok || secCtx.Name() != "v2token" {
		return false
	}
	if !secCtx.Can(r.Context(), rbac.ActionPush, project.NewNamespace(projectID).Resource(rbac.ResourceRepository)) {
		return false
	}
	ua := r.UserAgent()
	return strings.Contains(ua, "cosign") || strings.Contains(ua, "notation")
}
