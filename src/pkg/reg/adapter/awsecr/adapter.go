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

package awsecr

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsecrapi "github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/aws/smithy-go"

	"github.com/goharbor/harbor/src/lib/log"
	adp "github.com/goharbor/harbor/src/pkg/reg/adapter"
	"github.com/goharbor/harbor/src/pkg/reg/adapter/native"
	"github.com/goharbor/harbor/src/pkg/reg/model"
)

const (
	ecrPattern = "(?i)https://(?:api|(\\d+)\\.dkr)\\.ecr(?:-public|-fips)?\\.([\\w\\-]+)\\.(amazonaws\\.com(\\.cn)?|sc2s\\.sgov\\.gov|c2s\\.ic\\.gov)"
)

var (
	ecrRegexp = regexp.MustCompile(ecrPattern)
)

func init() {
	if err := adp.RegisterFactory(model.RegistryTypeAwsEcr, new(factory)); err != nil {
		log.Errorf("failed to register factory for %s: %v", model.RegistryTypeAwsEcr, err)
		return
	}
	log.Infof("the factory for adapter %s registered", model.RegistryTypeAwsEcr)
}

func newAdapter(registry *model.Registry) (*adapter, error) {
	_, region, err := parseAccountRegion(registry.URL)
	if err != nil {
		return nil, err
	}
	svc, err := getAwsSvc(
		region, registry.Credential.AccessKey, registry.Credential.AccessSecret, registry.Insecure, registry.CACertificate, nil)
	if err != nil {
		return nil, err
	}
	authorizer := NewAuth(registry.Credential.AccessKey, svc)
	return &adapter{
		registry: registry,
		Adapter:  native.NewAdapterWithAuthorizer(registry, authorizer),
		cacheSvc: svc,
	}, nil
}

func parseAccountRegion(url string) (string, string, error) {
	rs := ecrRegexp.FindStringSubmatch(url)
	if rs == nil || len(rs) < 3 {
		return "", "", errors.New("bad aws url")
	}
	return rs[1], strings.ToLower(rs[2]), nil
}

type factory struct {
}

// Create ...
func (f *factory) Create(r *model.Registry) (adp.Adapter, error) {
	return newAdapter(r)
}

// AdapterPattern ...
func (f *factory) AdapterPattern() *model.AdapterPattern {
	return getAdapterInfo()
}

var (
	_ adp.Adapter          = (*adapter)(nil)
	_ adp.ArtifactRegistry = (*adapter)(nil)
)

type adapter struct {
	*native.Adapter
	registry *model.Registry
	cacheSvc *awsecrapi.Client
}

func (*adapter) Info() (info *model.RegistryInfo, err error) {
	return &model.RegistryInfo{
		Type: model.RegistryTypeAwsEcr,
		SupportedResourceTypes: []string{
			model.ResourceTypeImage,
		},
		SupportedResourceFilters: []*model.FilterStyle{
			{
				Type:  model.FilterTypeName,
				Style: model.FilterStyleTypeText,
			},
			{
				Type:  model.FilterTypeTag,
				Style: model.FilterStyleTypeText,
			},
		},
		SupportedTriggers: []string{
			model.TriggerTypeManual,
			model.TriggerTypeScheduled,
		},
	}, nil
}

func getAdapterInfo() *model.AdapterPattern {
	var endpoints []*model.Endpoint
	// https://docs.aws.amazon.com/general/latest/gr/rande.html#regional-endpoints
	for _, e := range []string{
		"us-east-2",
		"us-east-1",
		"us-west-1",
		"us-west-2",
		"af-south-1",
		"ap-east-1",
		"ap-east-2",
		"ap-south-1",
		"ap-south-2",
		"ap-northeast-3",
		"ap-northeast-2",
		"ap-southeast-1",
		"ap-southeast-2",
		"ap-southeast-3",
		"ap-southeast-4",
		"ap-southeast-5",
		"ap-southeast-6",
		"ap-southeast-7",
		"ap-northeast-1",
		"ca-central-1",
		"ca-west-1",
		"cn-north-1",
		"cn-northwest-1",
		"eu-central-1",
		"eu-central-2",
		"eu-west-1",
		"eu-west-2",
		"eu-south-1",
		"eu-south-2",
		"eu-west-3",
		"eu-north-1",
		"il-central-1",
		"me-south-1",
		"me-central-1",
		"mx-central-1",
		"sa-east-1",
		"us-gov-east-1",
		"us-gov-west-1",
	} {
		// AWS China regions (aws-cn partition) use amazonaws.com.cn.
		domain := "amazonaws.com"
		if strings.HasPrefix(e, "cn-") {
			domain = "amazonaws.com.cn"
		}
		endpoints = append(endpoints, &model.Endpoint{
			Key:   e,
			Value: fmt.Sprintf("https://api.ecr.%s.%s", e, domain),
		})
	}
	info := &model.AdapterPattern{
		EndpointPattern: &model.EndpointPattern{
			EndpointType: model.EndpointPatternTypeList,
			Endpoints:    endpoints,
		},
	}
	return info
}

// HealthCheck checks health status of a registry
func (a *adapter) HealthCheck() (string, error) {
	if err := a.Ping(); err != nil {
		log.Errorf("failed to ping registry %s: %v", a.registry.URL, err)
		return model.Unhealthy, nil
	}
	return model.Healthy, nil
}

func (a *adapter) PrepareForPush(resources []*model.Resource) error {
	var (
		templatesLoaded bool
		templates       []types.RepositoryCreationTemplate
	)
	for _, resource := range resources {
		if resource == nil {
			return errors.New("the resource cannot be nil")
		}
		if resource.Metadata == nil {
			return errors.New("the metadata of resource cannot be nil")
		}
		if resource.Metadata.Repository == nil {
			return errors.New("the namespace of resource cannot be nil")
		}
		if len(resource.Metadata.Repository.Name) == 0 {
			return errors.New("the name of the namespace cannot be nil")
		}

		name := resource.Metadata.Repository.Name
		exist, err := a.checkRepository(name)
		if err != nil {
			return err
		}
		if exist {
			log.Infof("Namespace %s already exist in AWS ECR, skip it.", name)
			continue
		}
		if !templatesLoaded {
			templatesLoaded = true
			fetched, tplErr := a.listCreationTemplates(context.TODO())
			if tplErr != nil {
				if !isCreationTemplateFallbackError(tplErr) {
					return tplErr
				}
				log.Warningf("Unable to list AWS ECR repository creation templates, falling back to CreateRepository: %v", tplErr)
			} else {
				templates = fetched
			}
		}
		if prefix, ok := matchCreateOnPushTemplate(name, templates); ok {
			log.Infof("Namespace %s matches AWS ECR CREATE_ON_PUSH template %q; skipping CreateRepository.", name, prefix)
			continue
		}
		err = a.createRepository(name)
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *adapter) listCreationTemplates(ctx context.Context) ([]types.RepositoryCreationTemplate, error) {
	var (
		templates []types.RepositoryCreationTemplate
		nextToken *string
	)
	for {
		out, err := a.cacheSvc.DescribeRepositoryCreationTemplates(ctx, &awsecrapi.DescribeRepositoryCreationTemplatesInput{
			NextToken: nextToken,
		})
		if err != nil {
			return nil, err
		}
		templates = append(templates, out.RepositoryCreationTemplates...)
		if out.NextToken == nil || *out.NextToken == "" {
			return templates, nil
		}
		nextToken = out.NextToken
	}
}

func matchCreateOnPushTemplate(repository string, templates []types.RepositoryCreationTemplate) (string, bool) {
	var (
		bestPrefix string
		hasRoot    bool
	)
	for _, tpl := range templates {
		if tpl.Prefix == nil || *tpl.Prefix == "" {
			continue
		}
		if !slices.Contains(tpl.AppliedFor, types.RCTAppliedForCreateOnPush) {
			continue
		}
		prefix := *tpl.Prefix
		if prefix == "ROOT" {
			hasRoot = true
			continue
		}
		normalized := strings.TrimSuffix(prefix, "/")
		if normalized == "" {
			continue
		}
		// ECR appends an implicit "/" to non-ROOT template prefixes.
		if strings.HasPrefix(repository, normalized+"/") && len(normalized) > len(bestPrefix) {
			bestPrefix = normalized
		}
	}
	if bestPrefix != "" {
		return bestPrefix, true
	}
	if hasRoot {
		return "ROOT", true
	}
	return "", false
}

func isCreationTemplateFallbackError(err error) bool {
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.ErrorCode() {
	case "AccessDeniedException", "AccessDenied", "UnauthorizedOperation", "UnknownOperationException", "InvalidAction":
		return true
	default:
		return false
	}
}

func (a *adapter) checkRepository(repository string) (exists bool, err error) {
	out, err := a.cacheSvc.DescribeRepositories(context.TODO(), &awsecrapi.DescribeRepositoriesInput{
		RepositoryNames: []string{repository},
	})
	if err != nil {
		var notFound *types.RepositoryNotFoundException
		if errors.As(err, &notFound) {
			return false, nil
		}
		return false, err
	}
	return len(out.Repositories) > 0, nil
}

func (a *adapter) createRepository(repository string) error {
	_, err := a.cacheSvc.CreateRepository(context.TODO(), &awsecrapi.CreateRepositoryInput{
		RepositoryName: &repository,
	})
	if err != nil {
		var alreadyExists *types.RepositoryAlreadyExistsException
		if errors.As(err, &alreadyExists) {
			return nil
		}
		return err
	}
	return nil
}

// DeleteManifest ...
func (a *adapter) DeleteManifest(repository, reference string) error {
	_, err := a.cacheSvc.BatchDeleteImage(context.TODO(), &awsecrapi.BatchDeleteImageInput{
		RepositoryName: &repository,
		ImageIds:       []types.ImageIdentifier{{ImageTag: aws.String(reference)}},
	})
	return err
}

func (a *adapter) DeleteTag(repository, tag string) error {
	_, err := a.cacheSvc.BatchDeleteImage(context.TODO(), &awsecrapi.BatchDeleteImageInput{
		RepositoryName: &repository,
		ImageIds:       []types.ImageIdentifier{{ImageTag: aws.String(tag)}},
	})
	return err
}
