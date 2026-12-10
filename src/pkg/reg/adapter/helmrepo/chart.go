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
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/opencontainers/go-digest"
	"github.com/opencontainers/image-spec/specs-go"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sync/singleflight"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
)

const (
	// the media types used by Helm for charts stored in OCI registries
	configMediaType     = "application/vnd.cncf.helm.config.v1+json"
	chartLayerMediaType = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"
	// artifactTypeChart is the Harbor artifact type of Helm charts
	artifactTypeChart = "CHART"

	chartCacheTTL  = time.Hour
	chartCacheSize = 1024
)

var (
	ocispecVersioned = specs.Versioned{SchemaVersion: 2}

	chartCache = newTTLCache[*chartArtifact](chartCacheTTL, chartCacheSize)
	chartGroup singleflight.Group
)

// chartArtifact is a chart version of the repository laid out as an OCI artifact
type chartArtifact struct {
	archiveURL     string
	archiveDigest  digest.Digest
	archiveSize    int64
	config         []byte
	configDigest   digest.Digest
	manifest       []byte
	manifestDigest digest.Digest
}

func (r *chartRepo) artifactKey(name string, v *chartVersion) string {
	return strings.Join([]string{r.cacheKey(), name, v.Version, v.URLs[0], v.Digest, v.Created.String()}, "|")
}

// cachedArtifact returns the artifact of the chart version if it was generated before
func (r *chartRepo) cachedArtifact(name string, v *chartVersion) (*chartArtifact, bool) {
	return chartCache.get(r.artifactKey(name, v))
}

// artifact downloads the chart archive and generates the OCI artifact of the chart version
func (r *chartRepo) artifact(name string, v *chartVersion) (*chartArtifact, error) {
	key := r.artifactKey(name, v)
	if art, ok := chartCache.get(key); ok {
		return art, nil
	}
	res, err, _ := chartGroup.Do(key, func() (any, error) {
		if art, ok := chartCache.get(key); ok {
			return art, nil
		}
		archiveURL, err := resolveReferenceURL(r.baseURL, v.URLs[0])
		if err != nil {
			return nil, err
		}
		archive, err := r.download(archiveURL, maxArchiveSize)
		if err != nil {
			return nil, err
		}
		art, err := buildChartArtifact(name, v, archive)
		if err != nil {
			return nil, fmt.Errorf("chart %s:%s: %w", name, v.Version, err)
		}
		art.archiveURL = archiveURL
		chartCache.set(key, art)
		return art, nil
	})
	if err != nil {
		return nil, err
	}
	return res.(*chartArtifact), nil
}

// buildChartArtifact generates the manifest and config of the chart archive the same
// way as Push of helm.sh/helm/v3/pkg/registry does, with the creation time taken from
// the index entry. The result is byte-identical to the manifest pushed by Helm.
func buildChartArtifact(name string, v *chartVersion, archive []byte) (*chartArtifact, error) {
	archiveDigest := digest.FromBytes(archive)
	if expected := v.archiveDigest(); expected != "" && expected != archiveDigest.Encoded() {
		return nil, fmt.Errorf("the digest of the archive %s doesn't match the digest %s in the index", archiveDigest, v.Digest)
	}
	ch, err := loader.LoadArchive(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("failed to load the chart archive: %w", err)
	}
	meta := ch.Metadata
	if meta.Name != name || meta.Version != v.Version {
		return nil, fmt.Errorf("the archive contains chart %s:%s", meta.Name, meta.Version)
	}

	config, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	configDesc := ocispec.Descriptor{
		MediaType: configMediaType,
		Digest:    digest.FromBytes(config),
		Size:      int64(len(config)),
	}
	chartDesc := ocispec.Descriptor{
		MediaType: chartLayerMediaType,
		Digest:    archiveDigest,
		Size:      int64(len(archive)),
	}
	manifest, err := json.Marshal(ocispec.Manifest{
		Versioned:   ocispecVersioned,
		Config:      configDesc,
		Layers:      []ocispec.Descriptor{chartDesc},
		Annotations: ociAnnotations(meta, creationTime(v.Created)),
	})
	if err != nil {
		return nil, err
	}
	return &chartArtifact{
		archiveDigest:  archiveDigest,
		archiveSize:    chartDesc.Size,
		config:         config,
		configDigest:   configDesc.Digest,
		manifest:       manifest,
		manifestDigest: digest.FromBytes(manifest),
	}, nil
}

// creationTime formats the creation time of the chart version for the
// "org.opencontainers.image.created" annotation. Index entries without the
// "created" field use the Unix epoch to keep the manifest reproducible.
func creationTime(created time.Time) string {
	if created.IsZero() {
		created = time.Unix(0, 0)
	}
	return created.UTC().Format(time.RFC3339)
}

// immutableOCIAnnotations can't be overridden by the chart annotations
var immutableOCIAnnotations = []string{
	ocispec.AnnotationVersion,
	ocispec.AnnotationTitle,
}

// ociAnnotations mirrors generateOCIAnnotations of helm.sh/helm/v3/pkg/registry (v3.18),
// which is unexported. It must stay in sync with Helm to keep the generated manifests
// identical to the ones pushed by Helm.
func ociAnnotations(meta *chart.Metadata, created string) map[string]string {
	annotations := map[string]string{}
	addAnnotation(annotations, ocispec.AnnotationDescription, meta.Description)
	addAnnotation(annotations, ocispec.AnnotationTitle, meta.Name)
	addAnnotation(annotations, ocispec.AnnotationVersion, meta.Version)
	addAnnotation(annotations, ocispec.AnnotationURL, meta.Home)
	addAnnotation(annotations, ocispec.AnnotationCreated, created)
	if len(meta.Sources) > 0 {
		addAnnotation(annotations, ocispec.AnnotationSource, meta.Sources[0])
	}
	if len(meta.Maintainers) > 0 {
		var authors strings.Builder
		for i, maintainer := range meta.Maintainers {
			if len(maintainer.Name) > 0 {
				authors.WriteString(maintainer.Name)
			}
			if len(maintainer.Email) > 0 {
				authors.WriteString(" (")
				authors.WriteString(maintainer.Email)
				authors.WriteString(")")
			}
			if i < len(meta.Maintainers)-1 {
				authors.WriteString(", ")
			}
		}
		addAnnotation(annotations, ocispec.AnnotationAuthors, authors.String())
	}

chartAnnotations:
	for key, value := range meta.Annotations {
		for _, immutable := range immutableOCIAnnotations {
			if key == immutable {
				continue chartAnnotations
			}
		}
		annotations[key] = value
	}
	return annotations
}

// addAnnotation adds the annotation unless the value is blank
func addAnnotation(annotations map[string]string, key, value string) {
	if len(strings.TrimSpace(value)) > 0 {
		annotations[key] = value
	}
}
