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

package helmrepo

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
	"sigs.k8s.io/yaml"

	"github.com/goharbor/harbor/src/lib/errors"
)

const (
	indexFileName = "index.yaml"
	// indexCacheTTL bounds how long a change of the upstream index stays invisible.
	// Proxy cache checks the upstream manifest on every pull, so the index must not
	// be downloaded for each of them.
	indexCacheTTL   = 5 * time.Minute
	indexCacheSize  = 64
	maxIndexSize    = 100 << 20
	maxArchiveSize  = 100 << 20
	tagSeparator    = "_"
	semverBuildMeta = "+"
)

var (
	indexCache = newTTLCache[*indexFile](indexCacheTTL, indexCacheSize)
	indexGroup singleflight.Group
)

// chartRepo is the HTTP client of one Helm chart repository
type chartRepo struct {
	// baseURL is the repository URL without the trailing slash and index.yaml
	baseURL  string
	username string
	password string
	client   *http.Client
}

// indexFile contains the subset of the Helm repository index used by the adapter
type indexFile struct {
	Entries map[string][]*chartVersion `json:"entries"`
}

type chartVersion struct {
	Name    string    `json:"name"`
	Version string    `json:"version"`
	URLs    []string  `json:"urls"`
	Digest  string    `json:"digest,omitempty"`
	Created time.Time `json:"created,omitempty"`
}

// cacheKey separates the cached data of repositories accessed with different credentials
func (r *chartRepo) cacheKey() string {
	sum := sha256.Sum256([]byte(r.username + ":" + r.password))
	return r.baseURL + "#" + hex.EncodeToString(sum[:8])
}

// fetchIndex returns the parsed index.yaml of the repository
func (r *chartRepo) fetchIndex() (*indexFile, error) {
	key := r.cacheKey()
	if idx, ok := indexCache.get(key); ok {
		return idx, nil
	}
	v, err, _ := indexGroup.Do(key, func() (any, error) {
		if idx, ok := indexCache.get(key); ok {
			return idx, nil
		}
		data, err := r.download(r.baseURL+"/"+indexFileName, maxIndexSize)
		if err != nil {
			return nil, err
		}
		idx, err := parseIndex(data)
		if err != nil {
			return nil, fmt.Errorf("failed to parse %s of %s: %w", indexFileName, r.baseURL, err)
		}
		indexCache.set(key, idx)
		return idx, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*indexFile), nil
}

// parseIndex parses index.yaml and drops the entries which can't be served:
// entries without a version or a download URL and repeated versions of a chart
func parseIndex(data []byte) (*indexFile, error) {
	idx := &indexFile{}
	if err := yaml.Unmarshal(data, idx); err != nil {
		return nil, err
	}
	entries := make(map[string][]*chartVersion, len(idx.Entries))
	for name, versions := range idx.Entries {
		seen := map[string]struct{}{}
		var valid []*chartVersion
		for _, v := range versions {
			if v == nil || v.Version == "" || len(v.URLs) == 0 {
				continue
			}
			if _, exist := seen[v.Version]; exist {
				continue
			}
			seen[v.Version] = struct{}{}
			valid = append(valid, v)
		}
		if len(valid) > 0 {
			entries[name] = valid
		}
	}
	idx.Entries = entries
	return idx, nil
}

// archiveDigest returns the SHA-256 of the chart archive recorded in the index as lowercase hex,
// or an empty string when the index doesn't record it
func (v *chartVersion) archiveDigest() string {
	return strings.ToLower(strings.TrimPrefix(v.Digest, "sha256:"))
}

// lookup returns the chart version referenced by its version or by its OCI tag
func (idx *indexFile) lookup(name, reference string) *chartVersion {
	for _, v := range idx.Entries[name] {
		if v.Version == reference || versionToTag(v.Version) == reference {
			return v
		}
	}
	return nil
}

// versionToTag converts a chart version to an OCI tag. OCI tags can't contain "+",
// so it is replaced by "_", the same way Helm does it when pushing to a registry.
func versionToTag(version string) string {
	return strings.ReplaceAll(version, semverBuildMeta, tagSeparator)
}

// download returns the body of the URL, reading at most limit bytes.
// The credentials are only sent to the host of the repository, like Helm does.
func (r *chartRepo) download(rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if (r.username != "" || r.password != "") && sameHost(rawURL, r.baseURL) {
		req.SetBasicAuth(r.username, r.password)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download %s: %w", redact(rawURL), err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, errors.NotFoundError(fmt.Errorf("%s not found", redact(rawURL)))
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("failed to download %s: unexpected status code %d", redact(rawURL), resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", redact(rawURL), err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds the size limit of %d bytes", redact(rawURL), limit)
	}
	return data, nil
}

// resolveReferenceURL resolves the chart URL from the index against the repository URL.
// It mirrors repo.ResolveReferenceURL of Helm, which is not imported to keep the
// registry client of Helm out of the dependencies.
func resolveReferenceURL(baseURL, refURL string) (string, error) {
	ref, err := url.Parse(refURL)
	if err != nil {
		return "", fmt.Errorf("invalid chart URL %q: %w", refURL, err)
	}
	if ref.IsAbs() {
		return refURL, nil
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("invalid repository URL %q: %w", baseURL, err)
	}
	// ResolveReference needs a trailing slash to keep the last path element of the base
	base.RawPath = strings.TrimSuffix(base.RawPath, "/") + "/"
	base.Path = strings.TrimSuffix(base.Path, "/") + "/"
	resolved := base.ResolveReference(ref)
	resolved.RawQuery = base.RawQuery
	return resolved.String(), nil
}

func sameHost(a, b string) bool {
	ua, err := url.Parse(a)
	if err != nil {
		return false
	}
	ub, err := url.Parse(b)
	if err != nil {
		return false
	}
	return strings.EqualFold(ua.Host, ub.Host)
}

// redact removes the user info and query string, which may hold credentials, from the URL
func redact(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "<invalid URL>"
	}
	u.User = nil
	u.RawQuery = ""
	return u.String()
}
