package awsecr

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	awsecrapi "github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/goharbor/harbor/src/common/utils/test"
	adp "github.com/goharbor/harbor/src/pkg/reg/adapter"
	"github.com/goharbor/harbor/src/pkg/reg/adapter/native"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

func TestAdapter_NewAdapter(t *testing.T) {
	factory, err := adp.GetFactory("BadName")
	assert.Nil(t, factory)
	assert.NotNil(t, err)

	factory, err = adp.GetFactory(model.RegistryTypeAwsEcr)
	assert.Nil(t, err)
	assert.NotNil(t, factory)

	adapter, err := newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://api.ecr.test-region.amazonaws.com",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://123456.dkr.ecr.test-region.amazonaws.com",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://api.ecr.test-china-region.amazonaws.com.cn",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://123456.dkr.ecr.test-china-region.amazonaws.com.cn",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
	})
	assert.Nil(t, adapter)
	assert.NotNil(t, err)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://123456.dkr.ecr-fips.test-region.amazonaws.com",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://123456.dkr.ecr.us-isob-east-1.sc2s.sgov.gov",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://123456.dkr.ecr.us-iso-east-1.c2s.ic.gov",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://api.ecr-public.us-east-1.amazonaws.com",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)

	adapter, err = newAdapter(&model.Registry{
		Type: model.RegistryTypeAwsEcr,
		Credential: &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		},
		URL: "https://123456.DKR.ECR.TEST-REGION.AMAZONAWS.COM",
	})
	assert.Nil(t, err)
	assert.NotNil(t, adapter)
}

func TestParseAccountRegion(t *testing.T) {
	cases := []struct {
		url         string
		expectedID  string
		expectedReg string
		expectErr   bool
	}{
		{
			url:         "https://api.ecr.us-west-1.amazonaws.com",
			expectedID:  "",
			expectedReg: "us-west-1",
			expectErr:   false,
		},
		{
			url:         "https://123456.dkr.ecr.us-west-2.amazonaws.com",
			expectedID:  "123456",
			expectedReg: "us-west-2",
			expectErr:   false,
		},
		{
			url:         "https://123456.DKR.ECR.US-WEST-2.AMAZONAWS.COM",
			expectedID:  "123456",
			expectedReg: "us-west-2",
			expectErr:   false,
		},
		{
			url:         "HTTPS://API.ECR.CN-NORTH-1.AMAZONAWS.COM.CN",
			expectedID:  "",
			expectedReg: "cn-north-1",
			expectErr:   false,
		},
		{
			url:         "https://api.ecr-public.us-east-1.amazonaws.com",
			expectedID:  "",
			expectedReg: "us-east-1",
			expectErr:   false,
		},
		{
			url:         "https://123456.dkr.ecr-fips.us-gov-west-1.amazonaws.com",
			expectedID:  "123456",
			expectedReg: "us-gov-west-1",
			expectErr:   false,
		},
		{
			url:         "https://api.ecr.cn-north-1.amazonaws.com.cn",
			expectedID:  "",
			expectedReg: "cn-north-1",
			expectErr:   false,
		},
		{
			url:         "https://123456.dkr.ecr.us-isob-east-1.sc2s.sgov.gov",
			expectedID:  "123456",
			expectedReg: "us-isob-east-1",
			expectErr:   false,
		},
		{
			url:         "https://123456.dkr.ecr.us-iso-east-1.c2s.ic.gov",
			expectedID:  "123456",
			expectedReg: "us-iso-east-1",
			expectErr:   false,
		},
		{
			url:       "https://bad-url.com",
			expectErr: true,
		},
	}

	for _, c := range cases {
		id, reg, err := parseAccountRegion(c.url)
		if c.expectErr {
			assert.NotNil(t, err, "expected error for URL: %s", c.url)
		} else {
			if assert.Nil(t, err, "unexpected error for URL: %s", c.url) {
				assert.Equal(t, c.expectedID, id, "ID mismatch for URL: %s", c.url)
				assert.Equal(t, c.expectedReg, reg, "Region mismatch for URL: %s", c.url)
			}
		}
	}
}

func getMockAdapter(t *testing.T, hasCred, health bool) (*adapter, *httptest.Server) {
	server := test.NewServer(
		&test.RequestHandlerMapping{
			Method:  http.MethodGet,
			Pattern: "/v2/_catalog",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`
		{
			"repositories": [
					"test1"
			]
		}`))
			},
		},
		&test.RequestHandlerMapping{
			Method:  http.MethodGet,
			Pattern: "/v2/{repo}/tags/list",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`
			{
			    "name": "test1",
			    "tags": [
			        "latest"
			    ]
			}`))
			},
		},
		&test.RequestHandlerMapping{
			Method:  http.MethodGet,
			Pattern: "/v2/",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				fmt.Println(r.Method, r.URL)
				if health {
					w.WriteHeader(http.StatusOK)
				} else {
					w.WriteHeader(http.StatusBadRequest)
				}
			},
		},
		&test.RequestHandlerMapping{
			Method:  http.MethodGet,
			Pattern: "/",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				fmt.Println(r.Method, r.URL)
				w.WriteHeader(http.StatusOK)
			},
		},
		&test.RequestHandlerMapping{
			Method:  http.MethodPost,
			Pattern: "/",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				fmt.Println(r.Method, r.URL)
				if buf, e := io.ReadAll(&io.LimitedReader{R: r.Body, N: 80}); e == nil {
					fmt.Println("\t", string(buf))
				}
				w.WriteHeader(http.StatusOK)
			},
		},
	)

	registry := &model.Registry{
		Type: model.RegistryTypeAwsEcr,
		URL:  server.URL,
	}

	var svc *awsecrapi.Client
	if hasCred {
		registry.Credential = &model.Credential{
			AccessKey:    "xxx",
			AccessSecret: "ppp",
		}
		svc, _ = getAwsSvc(
			"test-region", registry.Credential.AccessKey, registry.Credential.AccessSecret, registry.Insecure, "", &server.URL)
	} else {
		svc, _ = getAwsSvc(
			"test-region", "", "", registry.Insecure, "", &server.URL)
	}
	return &adapter{
		registry: registry,
		Adapter:  native.NewAdapter(registry),
		cacheSvc: svc,
	}, server
}

func TestAdapter_Info(t *testing.T) {
	a, s := getMockAdapter(t, true, true)
	defer s.Close()
	info, err := a.Info()
	assert.Nil(t, err)
	assert.NotNil(t, info)

	assert.EqualValues(t, 1, len(info.SupportedResourceTypes))
	assert.EqualValues(t, model.ResourceTypeImage, info.SupportedResourceTypes[0])
}

func TestAdapter_HealthCheck(t *testing.T) {
	a, s := getMockAdapter(t, false, true)
	defer s.Close()
	status, err := a.HealthCheck()
	assert.Nil(t, err)
	assert.NotNil(t, status)
	assert.EqualValues(t, model.Healthy, status)

	a, s = getMockAdapter(t, true, false)
	defer s.Close()
	status, err = a.HealthCheck()
	assert.Nil(t, err)
	assert.NotNil(t, status)
	assert.EqualValues(t, model.Unhealthy, status)

	a, s = getMockAdapter(t, true, true)
	defer s.Close()
	status, err = a.HealthCheck()
	assert.Nil(t, err)
	assert.NotNil(t, status)
	assert.EqualValues(t, model.Healthy, status)
}

func TestAdapter_PrepareForPush(t *testing.T) {
	a, s := getMockAdapter(t, true, true)
	defer s.Close()
	resources := []*model.Resource{
		{
			Type: model.ResourceTypeImage,
			Metadata: &model.ResourceMetadata{
				Repository: &model.Repository{
					Name: "busybox",
				},
			},
		},
	}

	err := a.PrepareForPush(resources)
	assert.Nil(t, err)
}

func TestAdapter_PrepareForPush_CreationTemplates(t *testing.T) {
	type templateJSON struct {
		Prefix     string   `json:"prefix"`
		AppliedFor []string `json:"appliedFor"`
	}

	makeResources := func(names ...string) []*model.Resource {
		out := make([]*model.Resource, 0, len(names))
		for _, name := range names {
			out = append(out, &model.Resource{
				Type: model.ResourceTypeImage,
				Metadata: &model.ResourceMetadata{
					Repository: &model.Repository{Name: name},
				},
			})
		}
		return out
	}

	cases := []struct {
		name               string
		repos              []string
		existingRepos      map[string]bool
		templatePages      [][]templateJSON
		describeTplErrCode string
		describeTplStatus  int
		expectErr          bool
		expectedCreated    []string
		expectedTplCalls   int
	}{
		{
			name:  "skips create when CREATE_ON_PUSH prefix matches",
			repos: []string{"prod/app"},
			templatePages: [][]templateJSON{
				{{Prefix: "prod", AppliedFor: []string{"CREATE_ON_PUSH"}}},
			},
			expectedTplCalls: 1,
		},
		{
			name:  "enforces assumed slash boundary on prefix",
			repos: []string{"prod", "prod-app", "production/app", "prod/ok"},
			templatePages: [][]templateJSON{
				{{Prefix: "prod", AppliedFor: []string{"CREATE_ON_PUSH"}}},
			},
			expectedCreated:  []string{"prod", "prod-app", "production/app"},
			expectedTplCalls: 1,
		},
		{
			name:  "handles trailing slash in returned prefix",
			repos: []string{"prod/app"},
			templatePages: [][]templateJSON{
				{{Prefix: "prod/", AppliedFor: []string{"CREATE_ON_PUSH"}}},
			},
			expectedTplCalls: 1,
		},
		{
			name:  "uses ROOT template as fallback",
			repos: []string{"busybox", "other/app"},
			templatePages: [][]templateJSON{
				{{Prefix: "ROOT", AppliedFor: []string{"CREATE_ON_PUSH"}}},
			},
			expectedTplCalls: 1,
		},
		{
			name:  "ignores templates without CREATE_ON_PUSH",
			repos: []string{"prod/app"},
			templatePages: [][]templateJSON{
				{
					{Prefix: "prod", AppliedFor: []string{"PULL_THROUGH_CACHE", "REPLICATION"}},
					{Prefix: "ROOT", AppliedFor: []string{"PULL_THROUGH_CACHE"}},
				},
			},
			expectedCreated:  []string{"prod/app"},
			expectedTplCalls: 1,
		},
		{
			name:  "paginates DescribeRepositoryCreationTemplates and caches per call",
			repos: []string{"team-b/app1", "team-b/app2", "unmatched/app"},
			templatePages: [][]templateJSON{
				{{Prefix: "team-a", AppliedFor: []string{"CREATE_ON_PUSH"}}},
				{{Prefix: "team-b", AppliedFor: []string{"CREATE_ON_PUSH"}}},
			},
			expectedCreated:  []string{"unmatched/app"},
			expectedTplCalls: 2,
		},
		{
			name:          "skips template lookup when all repos already exist",
			repos:         []string{"existing/app"},
			existingRepos: map[string]bool{"existing/app": true},
			templatePages: [][]templateJSON{
				{{Prefix: "ROOT", AppliedFor: []string{"CREATE_ON_PUSH"}}},
			},
			expectedTplCalls: 0,
		},
		{
			name:               "falls back to CreateRepository on AccessDeniedException",
			repos:              []string{"prod/app"},
			describeTplErrCode: "AccessDeniedException",
			describeTplStatus:  http.StatusBadRequest,
			expectedCreated:    []string{"prod/app"},
			expectedTplCalls:   1,
		},
		{
			name:               "returns non-permission error from DescribeRepositoryCreationTemplates",
			repos:              []string{"prod/app"},
			describeTplErrCode: "InvalidParameterException",
			describeTplStatus:  http.StatusBadRequest,
			expectErr:          true,
			expectedTplCalls:   1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				mu       sync.Mutex
				created  []string
				tplCalls int
			)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				target := r.Header.Get("X-Amz-Target")
				op := target[strings.LastIndex(target, ".")+1:]
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")

				body, _ := io.ReadAll(r.Body)
				switch op {
				case "DescribeRepositories":
					var req struct {
						RepositoryNames []string `json:"repositoryNames"`
					}
					_ = json.Unmarshal(body, &req)
					name := req.RepositoryNames[0]
					if tc.existingRepos[name] {
						w.WriteHeader(http.StatusOK)
						_ = json.NewEncoder(w).Encode(map[string]any{
							"repositories": []map[string]string{{"repositoryName": name}},
						})
						return
					}
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{
						"__type":  "RepositoryNotFoundException",
						"message": "not found",
					})
				case "DescribeRepositoryCreationTemplates":
					mu.Lock()
					tplCalls++
					mu.Unlock()
					if tc.describeTplErrCode != "" {
						status := tc.describeTplStatus
						if status == 0 {
							status = http.StatusBadRequest
						}
						w.WriteHeader(status)
						_ = json.NewEncoder(w).Encode(map[string]string{
							"__type":  tc.describeTplErrCode,
							"message": "simulated error",
						})
						return
					}
					var req struct {
						NextToken string `json:"nextToken"`
					}
					_ = json.Unmarshal(body, &req)
					pageIdx := 0
					if req.NextToken == "page-2" {
						pageIdx = 1
					}
					resp := map[string]any{
						"repositoryCreationTemplates": tc.templatePages[pageIdx],
					}
					if pageIdx+1 < len(tc.templatePages) {
						resp["nextToken"] = "page-2"
					}
					w.WriteHeader(http.StatusOK)
					_ = json.NewEncoder(w).Encode(resp)
				case "CreateRepository":
					var req struct {
						RepositoryName string `json:"repositoryName"`
					}
					_ = json.Unmarshal(body, &req)
					mu.Lock()
					created = append(created, req.RepositoryName)
					mu.Unlock()
					w.WriteHeader(http.StatusOK)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"repository": map[string]string{"repositoryName": req.RepositoryName},
					})
				default:
					t.Errorf("unexpected ECR operation: %s", target)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()

			svc, err := getAwsSvc("test-region", "xxx", "ppp", true, "", &server.URL)
			require.NoError(t, err)
			a := &adapter{
				registry: &model.Registry{Type: model.RegistryTypeAwsEcr, URL: server.URL},
				Adapter:  native.NewAdapter(&model.Registry{Type: model.RegistryTypeAwsEcr, URL: server.URL}),
				cacheSvc: svc,
			}

			err = a.PrepareForPush(makeResources(tc.repos...))
			if tc.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			mu.Lock()
			defer mu.Unlock()
			assert.Equal(t, tc.expectedCreated, created)
			assert.Equal(t, tc.expectedTplCalls, tplCalls)
		})
	}
}

func TestAdapter_FetchImages(t *testing.T) {
	a, s := getMockAdapter(t, true, true)
	defer s.Close()
	resources, err := a.FetchArtifacts([]*model.Filter{
		{
			Type:  model.FilterTypeName,
			Value: "*",
		},
		{
			Type:  model.FilterTypeTag,
			Value: "*",
		},
	})
	assert.Nil(t, err)
	assert.NotNil(t, resources)
	assert.Equal(t, 1, len(resources))
}

func TestAwsAuthCredential_Modify(t *testing.T) {
	et := time.Now().Add(time.Second).Unix()
	server := test.NewServer(
		&test.RequestHandlerMapping{
			Method:  http.MethodPost,
			Pattern: "/",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				fmt.Println(r.Method, r.URL)
				if buf, e := io.ReadAll(&io.LimitedReader{R: r.Body, N: 80}); e == nil {
					fmt.Println("\t", string(buf))
				}
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(fmt.Sprintf(`
{
   "authorizationData" : [
      {
         "expiresAt" : %d,
         "proxyEndpoint" : "https://12345.dkr.ecr.ap-northeast-1.amazonaws.com",
         "authorizationToken" : "QVdTOmV5SndZWGxzYjJGa0lqb2llRlJNTkdSbWMyZE5RM0pXYWtoVWRrdzRNVVJIT1d0NFNXRlJjVEpET0c5cVZVUlFWRUkxUVVoS1ZDOVJjbXBIV0d4RlN6ZFZlR0UxTnk5TVdVSXdSU3RyVlRBNVRrSnVXbmhoUVdKaFlVZzFOV3d3YzJ4RVNIcHdZVWRZWTA4dmVGbHFjakphV1VKaE1YUlVkMU5JV2xWU1UxbzNSaTlKTHpaMFlXaFVPV1pXTldoelRXcFZiQ3R1SzBndlptdEtWMmMxYW5wclJrTXpkRXgzWkd4MFdWaE1PREZzV1dGWGQzVjJkbG94YkZKbFVrRnBhbVZYU1cxRksyRk9WM3AzVm1jM1N6aFNTMmhvYzBkRlFXNXRRbEJ4WkRGTVNuRkpjR2hUTldaNmJrazFNWEpPWmtwNU1WUnRMMVZNVFZZMVNYVkJjV1ZHYzA5MFUycEhkRTlFWVhsdGNrVlFXamhYUTBkR05YRklTWFE0UmtSTWNGQllPWFZoYW14NmNrbENkamROVkRsVk1UWlpkVlJpZDFaSWJYRjZPRGQ0VDNKdGVIaFRSR0Z2TDNCVU5qUXhja2w1YkhwUFJHUmpUMEpWWVdGUmRsWnpjak5TUzFaaFpEUmhaVkJ3ZUNzMGVYa3dhR2ROZW5sd1RVWkdRMkV3ZEVveU5HeEVNVVpUTWtkVWFXRlhMemMyVlRoTE9WWndNMEZ6WjFWaU4zbHZZbmhaY2tNNGFqVTRiMlJ4WlVWV01GbEtMekJTWWxSU1FYTjJiM1JEV1VzcllrSlJMM3BOUldjelN6UnpNa0lySzBGclIyUTJNM2MyZEd0VUx6VnBVWFZYY1UxdGJXcGxZMVF2TlRGc04wRm9UMFJzYlRKME5rbzRUamhvTXpkbWJVOWlMMkpXWTA1a09GWTVTM0ptWmtGQk1HTllSVTE1UWk5T1RIcHlaMEpwWWtOUmFFdHNiSEJTYlU5YVNHOHpWemxpV1haTmMzcHJVM0Z0YkU5clpUQmxjbU5GVTAxS1oycHRNV1Z5TDBKMlJHbGxVVEJDTWpSWVpHRjNLMDlGWkUxeVExTlRORll2ZDFFM1dWUXJRVFY0SzJScWNHWmhiREI1UkN0YVltOXdUelF3YlZBNFpXSlpLMUkxYld4VGRDOU9NblpxVDA1clMxbE9aemh3WVUxbVVFVjVja3BXT0ZSME4zUlVPR2MzV0ZaS1RVOVJOSEpqUlVaV09HbHBSVE5LVFRGc1RqRXljSGxOVFVGbk5sbGtNM3A0UW1OWFZrWkhRM1ZuVEhZNU1DOVhRVVJtTlV4TWFHbHFXRTh6YzNFd1dVaGtWRUkzUjBObVdtaGlla3huWjJsT2FVRXZXa2tyU1hSWlZUQnFUR2xxVGxoV1ZEWmFiRGcwZVdzM2IzWTVOVnBhZVUxUVFteHdjVkJLYkVsbU0yWkdWamc0UXpJdmVtTnNSeXQxYW1kb1VYVkxkM0U1ZEROdlVGZ3piaXREUm5oMVFqTnVTREZDVURGVlVVbEtVbGx5UlRaRUt6TkJPRWM1UVVabVVIRkNkMVZUWmpCSE5qbHlhM056YlhKdU1XMTVUa3RWZFZCemRETkplREpaY214ckswZFBOazB4ZG5GU2JsSXJUVTFUWmxSMmFtRlFOMXBEVW5CQmVFWTJZeXN5VlZKWVJrdElObEkyVDNCcGJFSktRV3N4UkhBMGRFNVBiVzAyYzJsalRFWjBjek0zTm1OUGNWWTRUMjkwVldZeGVrRjVZVGgxTlc5VWRGUkRUemcxZVVKVWFXNXNkMVZ1WmpZcmNtOHljVXRoVUZGWFdVZzNhamhWWkVaS05EUXdMMHRzVEdwNVlXSmlia1ZJTjNsRVpGRnhXRnBQTkVNeFptRlNZeTgyYUVwdEsxQXZXSEJETXpaSE0zTk9iWGgySzJKQlJHUXlUakZVYm1JMVJFZElZVVJTY2tsYU1uWkNiMHBRUW5GYVUwbGhRazV4YkZWUldWQjNUVEpEVjJzdlVVRTRlRVJDTjNsRlIwTnFSWFJuUFQwaUxDSmtZWFJoYTJWNUlqb2lRVkZGUWtGSVowRk5aa3RFYkVsdmNFTTJlbk13WWsxa1VuSlpVMGhoTDBNek9XdERjbU5RT0d0V2NISkZPV1lyYTFGQlFVRklOSGRtUVZsS1MyOWFTV2gyWTA1QlVXTkhiMGM0ZDJKUlNVSkJSRUp2UW1kcmNXaHJhVWM1ZHpCQ1FuZEZkMGhuV1VwWlNWcEpRVmRWUkVKQlJYVk5Ra1ZGUkVVNVpESnBPVVJNVUZrek5Ga3JTMmRCU1VKRlNVRTNNVnA2T1c1eVQzSjNVMnBhUW1Wc1YyOTBNRUpwY0VwbVoyTkhhbU5FU3k5WVEwY3JNSGxvTDFFNVpuZ3pVemc0WjFVMFQxQkVabVpVV1d4UFRUQTVPSGhvUjJWWmJscEZRV3hyZUN0ek1EMGlMQ0oyWlhKemFXOXVJam9pTWlJc0luUjVjR1VpT2lKRVFWUkJYMHRGV1NJc0ltVjRjR2x5WVhScGIyNGlPakUxTmpFME9EVXpNemg5"
      }
   ]
}
`, et)))
			},
		},
	)
	defer server.Close()
	svc, err := getAwsSvc(
		"test-region", "xxx", "ppp", true, "", &server.URL)
	require.Nil(t, err)
	a, _ := NewAuth("xxx", svc).(*awsAuthCredential)
	req := httptest.NewRequest(http.MethodGet, "https://1234.DKR.ECR.TEST-REGION.AMAZONAWS.COM/v2/", nil)
	err = a.Modify(req)
	require.Nil(t, err)
	err = a.Modify(req)
	require.Nil(t, err)
	time.Sleep(150 * time.Millisecond)
	err = a.Modify(req)
	require.Nil(t, err)
}

func TestGetAdapterInfo_ChinaRegionEndpoints(t *testing.T) {
	info := getAdapterInfo()
	endpoints := info.EndpointPattern.Endpoints
	endpointMap := make(map[string]string, len(endpoints))
	for _, ep := range endpoints {
		endpointMap[ep.Key] = ep.Value
	}

	// China regions must use amazonaws.com.cn
	assert.Equal(t, "https://api.ecr.cn-north-1.amazonaws.com.cn", endpointMap["cn-north-1"])
	assert.Equal(t, "https://api.ecr.cn-northwest-1.amazonaws.com.cn", endpointMap["cn-northwest-1"])

	// Standard regions must use amazonaws.com
	assert.Equal(t, "https://api.ecr.us-east-1.amazonaws.com", endpointMap["us-east-1"])
	assert.Equal(t, "https://api.ecr.ap-southeast-1.amazonaws.com", endpointMap["ap-southeast-1"])
	assert.Equal(t, "https://api.ecr.eu-west-1.amazonaws.com", endpointMap["eu-west-1"])
}

var urlForBenchmark = []string{
	"https://1234.dkr.ecr.test-region.amazonaws.com/v2/",
	"https://api.ecr.test-region.amazonaws.com",
	"https://test-region.amazonaws.com",
}

func compileRegexpEveryTime(url string) (string, string, error) {
	rs := regexp.MustCompile(ecrPattern).FindStringSubmatch(url)
	if rs == nil {
		return "", "", errors.New("bad aws url")
	}
	return rs[1], rs[2], nil
}

func BenchmarkGetAccountRegion(b *testing.B) {
	for b.Loop() {
		for _, url := range urlForBenchmark {
			parseAccountRegion(url)
		}
	}
}

func BenchmarkCompileRegexpEveryTime(b *testing.B) {
	for b.Loop() {
		for _, url := range urlForBenchmark {
			compileRegexpEveryTime(url)
		}
	}
}
