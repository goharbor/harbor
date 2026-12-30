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
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { fakeAsync, tick } from '@angular/core/testing';
import { ConfigurationService } from '../../../services/config.service';
import { SessionService } from '../../../shared/services/session.service';
import { of } from 'rxjs';
import { delay } from 'rxjs/operators';
import { ProjectService } from '../../../shared/services';
import { MessageHandlerService } from '../../../shared/services/message-handler.service';
import { FilterComponent } from '../../../shared/components/filter/filter.component';
import { ProjectsComponent } from './projects.component';
import { SharedTestingModule } from '../../../shared/shared.module';
describe('ProjectComponent', () => {
    let component: ProjectsComponent;
    let fixture: ComponentFixture<ProjectsComponent>;
    const mockSessionService = {
        getCurrentUser: () => {
            return of({
                user_id: 1,
            });
        },
    };
    const mockConfigurationService = {
        getConfiguration: () => {
            return of({
                auth_mode: {
                    value: 'oidc_auth',
                    editable: false,
                },
                primary_auth_mode: {
                    value: false,
                    editable: true,
                },
                count_per_project: {
                    value: -1,
                    editable: true,
                },
                email_from: {
                    value: 'admin \u003csamplin@mydomain.com\u003e',
                    editable: true,
                },
                email_host: {
                    value: 'smtp.mydomain.com',
                    editable: true,
                },
                email_identity: {
                    value: '',
                    editable: true,
                },
                email_insecure: {
                    value: false,
                    editable: true,
                },
                email_port: {
                    value: 25,
                    editable: true,
                },
                email_ssl: {
                    value: false,
                    editable: true,
                },
                email_username: {
                    value: 'sample_admin@mydomain.com',
                    editable: true,
                },
                http_authproxy_endpoint: {
                    value: '',
                    editable: true,
                },
                http_authproxy_skip_search: {
                    value: false,
                    editable: true,
                },
                http_authproxy_tokenreview_endpoint: {
                    value: '',
                    editable: true,
                },
                http_authproxy_verify_cert: {
                    value: true,
                    editable: true,
                },
                ldap_base_dn: {
                    value: '',
                    editable: true,
                },
                ldap_filter: {
                    value: '',
                    editable: true,
                },
                ldap_group_admin_dn: {
                    value: '',
                    editable: true,
                },
                ldap_group_attribute_name: {
                    value: '',
                    editable: true,
                },
                ldap_group_base_dn: {
                    value: '',
                    editable: true,
                },
                ldap_group_membership_attribute: {
                    value: 'memberof',
                    editable: true,
                },
                ldap_group_search_filter: {
                    value: '',
                    editable: true,
                },
                ldap_group_search_scope: {
                    value: 2,
                    editable: true,
                },
                ldap_scope: {
                    value: 2,
                    editable: true,
                },
                ldap_search_dn: {
                    value: '',
                    editable: true,
                },
                ldap_timeout: {
                    value: 5,
                    editable: true,
                },
                ldap_uid: {
                    value: 'cn',
                    editable: true,
                },
                ldap_url: {
                    value: '',
                    editable: true,
                },
                ldap_verify_cert: {
                    value: true,
                    editable: true,
                },
                notification_enable: {
                    value: true,
                    editable: true,
                },
                oidc_client_id: {
                    value: 'harb-https',
                    editable: true,
                },
                oidc_endpoint: {
                    value: 'https://10.158..96:5554/dex',
                    editable: true,
                },
                oidc_groups_claim: {
                    value: '',
                    editable: true,
                },
                oidc_name: {
                    value: 'dex',
                    editable: true,
                },
                oidc_scope: {
                    value: 'openid,profilline_access',
                    editable: true,
                },
                oidc_verify_cert: {
                    value: false,
                    editable: true,
                },
                project_creation_restriction: {
                    value: 'everyone',
                    editable: true,
                },
                quota_per_project_enable: {
                    value: true,
                    editable: true,
                },
                read_only: {
                    value: false,
                    editable: true,
                },
                robot_token_duration: {
                    value: 43200,
                    editable: true,
                },
                scan_all_policy: {
                    value: null,
                    editable: true,
                },
                self_registration: {
                    value: false,
                    editable: true,
                },
                storage_per_project: {
                    value: -1,
                    editable: true,
                },
                token_expiration: {
                    value: 30,
                    editable: true,
                },
                uaa_client_id: {
                    value: '',
                    editable: true,
                },
                uaa_client_secret: {
                    value: '',
                    editable: true,
                },
                uaa_endpoint: {
                    value: '',
                    editable: true,
                },
                uaa_verify_cert: {
                    value: false,
                    editable: true,
                },
            });
        },
    };
    const mockProjectService = {
        listProjects() {
            return of({
                body: [],
            }).pipe(delay(0));
        },
    };
    const mockMessageHandlerService = {
        refresh() {},
        showSuccess() {},
    };
    beforeEach(async () => {
        await TestBed.configureTestingModule({
            schemas: [CUSTOM_ELEMENTS_SCHEMA],
            imports: [SharedTestingModule],
            declarations: [ProjectsComponent, FilterComponent],
            providers: [
                { provide: SessionService, useValue: mockSessionService },
                {
                    provide: ConfigurationService,
                    useValue: mockConfigurationService,
                },
                { provide: ProjectService, useValue: mockProjectService },
                {
                    provide: MessageHandlerService,
                    useValue: mockMessageHandlerService,
                },
            ],
        }).compileComponents();
    });

    beforeEach(() => {
        fixture = TestBed.createComponent(ProjectsComponent);
        component = fixture.componentInstance;
        fixture.detectChanges();
    });

    it('should create', () => {
        expect(component).toBeTruthy();
    });

    it('should pass auth_only when searching with the internal filter', fakeAsync(() => {
        const spy = spyOn(
            (component as any).proService,
            'listProjects'
        ).and.returnValue(of({ body: [] }));
        // the ListProjectComponent view child is not declared in this test
        // bed, stub the state the search pipeline mutates
        component.listProject = {
            currentPage: 1,
            searchKeyword: '',
            selectedRow: [],
            loading: false,
            filteredType: 2,
            pageSize: 10,
        } as any;
        component.filterComponent.filterTerms.next('internal-proj');
        tick(600);
        const args = spy.calls.mostRecent().args;
        expect(args[0]).toEqual('internal-proj');
        expect(args[1]).toEqual('auth_only');
        expect(args[2]).toEqual(1);
    }));

    it('should map the filter dropdown to the public query param when searching', fakeAsync(() => {
        const spy = spyOn(
            (component as any).proService,
            'listProjects'
        ).and.returnValue(of({ body: [] }));
        component.listProject = {
            currentPage: 1,
            searchKeyword: '',
            selectedRow: [],
            loading: false,
            pageSize: 10,
        } as any;
        // private filter
        component.listProject.filteredType = 1;
        component.filterComponent.filterTerms.next('private-proj');
        tick(600);
        expect(spy.calls.mostRecent().args[1]).toEqual(0);
        // public filter
        component.listProject.filteredType = 3;
        component.filterComponent.filterTerms.next('public-proj');
        tick(600);
        expect(spy.calls.mostRecent().args[1]).toEqual(1);
    }));
});
