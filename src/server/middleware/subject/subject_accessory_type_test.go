package subject

import (
	"testing"

	"github.com/docker/distribution/manifest/schema2"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"

	accessorymodel "github.com/goharbor/harbor/src/pkg/accessory/model"
)

func TestAccessoryTypeFor(t *testing.T) {
	bundle := func(predicateType string) *ocispec.Manifest {
		mf := &ocispec.Manifest{
			ArtifactType: mediaTypeCosignArtifactType,
			Config:       ocispec.Descriptor{MediaType: ocispec.MediaTypeEmptyJSON},
		}
		if predicateType != "" {
			mf.Annotations = map[string]string{cosignBundlePredicateTypeAnnotation: predicateType}
		}
		return mf
	}

	tests := []struct {
		name     string
		manifest *ocispec.Manifest
		want     string
	}{
		{
			name:     "cosign v3 signature bundle",
			manifest: bundle(cosignBundleSignaturePredicateType),
			want:     accessorymodel.TypeCosignSignature,
		},
		{
			name:     "cosign v3 SLSA attestation bundle is not a signature",
			manifest: bundle("https://slsa.dev/provenance/v1"),
			want:     accessorymodel.TypeSigstoreAttestation,
		},
		{
			name:     "bundle without the predicate type annotation is not a signature",
			manifest: bundle(""),
			want:     accessorymodel.TypeSigstoreAttestation,
		},
		{
			name: "cosign v2 config is a signature",
			manifest: &ocispec.Manifest{
				Config: ocispec.Descriptor{MediaType: mediaTypeCosignConfig},
			},
			want: accessorymodel.TypeCosignSignature,
		},
		{
			name: "notation signature",
			manifest: &ocispec.Manifest{
				ArtifactType: mediaTypeNotationLayer,
				Config:       ocispec.Descriptor{MediaType: ocispec.MediaTypeEmptyJSON},
			},
			want: accessorymodel.TypeNotationSignature,
		},
		{
			name: "harbor sbom",
			manifest: &ocispec.Manifest{
				ArtifactType: mediaTypeHarborSBOM,
				Config:       ocispec.Descriptor{MediaType: ocispec.MediaTypeEmptyJSON},
			},
			want: accessorymodel.TypeHarborSBOM,
		},
		{
			name: "nydus accelerated image",
			manifest: &ocispec.Manifest{
				Config: ocispec.Descriptor{MediaType: schema2.MediaTypeImageConfig},
				Layers: []ocispec.Descriptor{{
					Annotations: map[string]string{layerAnnotationNydusBootstrap: "true"},
				}},
			},
			want: accessorymodel.TypeNydusAccelerator,
		},
		{
			name: "plain image is a subject accessory",
			manifest: &ocispec.Manifest{
				Config: ocispec.Descriptor{MediaType: ocispec.MediaTypeImageConfig},
			},
			want: accessorymodel.TypeSubject,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, accessoryTypeFor(tt.manifest))
		})
	}
}
