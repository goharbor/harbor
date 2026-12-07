package util

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/goharbor/harbor/src/lib/q"
	"github.com/goharbor/harbor/src/pkg/accessory"
	"github.com/goharbor/harbor/src/pkg/accessory/model"
	"github.com/goharbor/harbor/src/pkg/accessory/model/base"
)

// fakeAccessoryManager implements only List, the other methods are never called.
type fakeAccessoryManager struct {
	accessory.Manager
	accs []model.Accessory
}

func (f *fakeAccessoryManager) List(ctx context.Context, query *q.Query) ([]model.Accessory, error) {
	return f.accs, nil
}

func TestSkipPolicyChecking(t *testing.T) {
	tests := []struct {
		name string
		typ  string
		want bool
	}{
		{
			name: "sigstore attestation is exempt from the pull policies",
			typ:  model.TypeSigstoreAttestation,
			want: true,
		},
		{
			name: "other accessory types are not exempt",
			typ:  model.TypeSubject,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := accessory.Mgr
			defer func() { accessory.Mgr = orig }()
			accessory.Mgr = &fakeAccessoryManager{accs: []model.Accessory{
				&base.Default{Data: model.AccessoryData{ID: 1, ArtifactID: 1, Type: tt.typ}},
			}}

			r := httptest.NewRequest(http.MethodGet, "/v2/library/app/manifests/latest", nil)
			skip, err := SkipPolicyChecking(r, 1, 1)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, skip)
		})
	}
}
