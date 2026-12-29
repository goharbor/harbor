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
import { TestBed, getTestBed } from '@angular/core/testing';
import {
    HttpTestingController,
    provideHttpClientTesting,
} from '@angular/common/http/testing';
import {
    provideHttpClient,
    withInterceptorsFromDi,
} from '@angular/common/http';
import { ProjectDefaultService, ProjectService } from './project.service';

describe('ProjectDefaultService', () => {
    let injector: TestBed;
    let service: ProjectDefaultService;
    let httpMock: HttpTestingController;

    beforeEach(() => {
        TestBed.configureTestingModule({
            providers: [
                ProjectDefaultService,
                { provide: ProjectService, useExisting: ProjectDefaultService },
                provideHttpClient(withInterceptorsFromDi()),
                provideHttpClientTesting(),
            ],
        });
        injector = getTestBed();
        service = injector.inject(ProjectDefaultService);
        httpMock = injector.inject(HttpTestingController);
    });

    afterEach(() => {
        httpMock.verify();
    });

    it('should be created', () => {
        expect(service).toBeTruthy();
    });

    it('should request internal projects via the visibility query', () => {
        service.listProjects('', 'auth_only', 1, 10).subscribe();

        const req = httpMock.expectOne(
            request => request.url.indexOf('/projects') >= 0
        );
        expect(req.request.method).toEqual('GET');
        expect(req.request.params.get('q')).toEqual('visibility=internal');
        // the boolean "public" param must not be set for internal projects
        expect(req.request.params.get('public')).toBeNull();
        req.flush([]);
    });

    it('should request public projects via the boolean public param', () => {
        service.listProjects('', 1, 1, 10).subscribe();

        const req = httpMock.expectOne(
            request => request.url.indexOf('/projects') >= 0
        );
        expect(req.request.params.get('public')).toEqual('1');
        expect(req.request.params.get('q')).toBeNull();
        req.flush([]);
    });

    it('should request private projects via the boolean public param', () => {
        service.listProjects('', 0, 1, 10).subscribe();

        const req = httpMock.expectOne(
            request => request.url.indexOf('/projects') >= 0
        );
        expect(req.request.params.get('public')).toEqual('0');
        expect(req.request.params.get('q')).toBeNull();
        req.flush([]);
    });

    it('should pass the access level through when updating the project policy', () => {
        const policy = {
            Public: 'auth_only',
            ContentTrust: false,
            ContentTrustCosign: false,
            PreventVulImg: false,
            PreventVulImgSeverity: 'low',
            ScanImgOnPush: false,
            GenerateSbomOnPush: false,
            ProxyCacheEnabled: false,
            RegistryId: null,
            ProxySpeedKb: -1,
            MaxUpstreamConn: -1,
            ProxyCacheLocalOnNotFound: false,
            ProxyReferrerAPI: false,
            ProxyCacheFilterPattern: null,
            ProxyCacheFilterKind: 'doublestar',
        } as any;
        service.updateProjectPolicy(1, policy, 'true', {}).subscribe();

        const req = httpMock.expectOne(
            request => request.url.indexOf('/projects/1') >= 0
        );
        expect(req.request.method).toEqual('PUT');
        expect(req.request.body.metadata.public).toEqual('auth_only');
        req.flush({});
    });

    it('should send the access level as-is when creating a project', () => {
        service
            .createProject('my-project', { public: 'auth_only' }, -1, 0)
            .subscribe();

        const req = httpMock.expectOne(
            request => request.url.indexOf('/projects') >= 0
        );
        expect(req.request.method).toEqual('POST');
        const body =
            typeof req.request.body === 'string'
                ? JSON.parse(req.request.body)
                : req.request.body;
        expect(body.metadata.public).toEqual('auth_only');
        req.flush({});
    });

    it('should map a boolean public flag when creating a project', () => {
        service
            .createProject('my-project', { public: true }, -1, 0)
            .subscribe();
        let req = httpMock.expectOne(
            request => request.url.indexOf('/projects') >= 0
        );
        let body =
            typeof req.request.body === 'string'
                ? JSON.parse(req.request.body)
                : req.request.body;
        expect(body.metadata.public).toEqual('true');
        req.flush({});

        service
            .createProject('my-project', { public: false }, -1, 0)
            .subscribe();
        req = httpMock.expectOne(
            request => request.url.indexOf('/projects') >= 0
        );
        body =
            typeof req.request.body === 'string'
                ? JSON.parse(req.request.body)
                : req.request.body;
        expect(body.metadata.public).toEqual('false');
        req.flush({});
    });
});
