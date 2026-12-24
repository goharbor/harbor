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
import {
    ComponentFixture,
    fakeAsync,
    TestBed,
    tick,
} from '@angular/core/testing';
import { NO_ERRORS_SCHEMA } from '@angular/core';
import { SystemRobotAccountsComponent } from './system-robot-accounts.component';
import { RobotService } from '../../../../../ng-swagger-gen/services/robot.service';
import {
    HttpErrorResponse,
    HttpHeaders,
    HttpResponse,
    provideHttpClient,
    withInterceptorsFromDi,
} from '@angular/common/http';
import { of, throwError } from 'rxjs';
import { delay } from 'rxjs/operators';
import { Robot } from '../../../../../ng-swagger-gen/models/robot';
import { Action, PermissionsKinds, Resource } from './system-robot-util';
import { Project } from '../../../../../ng-swagger-gen/models/project';
import { ProjectService } from '../../../../../ng-swagger-gen/services/project.service';
import { MessageHandlerService } from '../../../shared/services/message-handler.service';
import { OperationService } from '../../../shared/components/operation/operation.service';
import { ConfirmationDialogService } from '../../global-confirmation-dialog/confirmation-dialog.service';
import { TranslateModule, TranslateService } from '@ngx-translate/core';
import { CommonModule } from '@angular/common';
import { ClarityModule } from '@clr/angular';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { RouterTestingModule } from '@angular/router/testing';
import { BrowserAnimationsModule } from '@angular/platform-browser/animations';
import { HarborDatetimePipe } from '../../../shared/pipes/harbor-datetime.pipe';
import { FilterComponent } from '../../../shared/components/filter/filter.component';

describe('SystemRobotAccountsComponent', () => {
    let component: SystemRobotAccountsComponent;
    let fixture: ComponentFixture<SystemRobotAccountsComponent>;
    const project1: Project = {
        project_id: 1,
        name: 'project1',
    };
    const project2: Project = {
        project_id: 2,
        name: 'project2',
    };
    const project3: Project = {
        project_id: 3,
        name: 'project3',
    };
    const robot1: Robot = {
        id: 1,
        name: 'robot1',
        level: PermissionsKinds.SYSTEM,
        disable: false,
        expires_at: (new Date().getTime() + 100000) % 1000,
        description: 'for test',
        secret: 'tthf54hfth4545dfgd5g454grd54gd54g',
        permissions: [
            {
                kind: PermissionsKinds.PROJECT,
                namespace: 'project1',
                access: [
                    {
                        resource: Resource.ARTIFACT,
                        action: Action.PUSH,
                    },
                ],
            },
        ],
    };
    const robot2: Robot = {
        id: 2,
        name: 'robot2',
        level: PermissionsKinds.SYSTEM,
        disable: false,
        expires_at: (new Date().getTime() + 100000) % 1000,
        description: 'for test',
        secret: 'fsdf454654654fs6dfe',
        permissions: [
            {
                kind: PermissionsKinds.PROJECT,
                namespace: 'project2',
                access: [
                    {
                        resource: Resource.ARTIFACT,
                        action: Action.PUSH,
                    },
                ],
            },
        ],
    };
    const robot3: Robot = {
        id: 3,
        name: 'robot3',
        level: PermissionsKinds.SYSTEM,
        disable: false,
        expires_at: (new Date().getTime() + 100000) % 1000,
        description: 'for test',
        secret: 'fsdg48454fse84',
        permissions: [
            {
                kind: PermissionsKinds.PROJECT,
                namespace: 'project3',
                access: [
                    {
                        resource: Resource.ARTIFACT,
                        action: Action.PUSH,
                    },
                ],
            },
        ],
    };
    const mockProjectService = {
        listProjectsResponse: () => {
            const res: HttpResponse<Array<Project>> = new HttpResponse<
                Array<Project>
            >({
                headers: new HttpHeaders({ 'x-total-count': '3' }),
                body: [project1, project2, project3],
            });
            return of(res).pipe(delay(0));
        },
    };
    const fakedRobotService = {
        ListRobotResponse() {
            const res: HttpResponse<Array<Robot>> = new HttpResponse<
                Array<Robot>
            >({
                headers: new HttpHeaders({ 'x-total-count': '3' }),
                body: [robot1, robot2, robot3],
            });
            return of(res).pipe(delay(0));
        },
    };
    const fakedMessageHandlerService = {
        showSuccess() {},
        error() {},
        handleError() {},
    };
    beforeEach(async () => {
        await TestBed.configureTestingModule({
            declarations: [
                SystemRobotAccountsComponent,
                HarborDatetimePipe,
                FilterComponent,
            ],
            schemas: [NO_ERRORS_SCHEMA],
            imports: [
                TranslateModule.forRoot(),
                CommonModule,
                ClarityModule,
                RouterTestingModule,
                BrowserAnimationsModule,
            ],
            providers: [
                TranslateService,
                {
                    provide: MessageHandlerService,
                    useValue: fakedMessageHandlerService,
                },
                ConfirmationDialogService,
                OperationService,
                { provide: RobotService, useValue: fakedRobotService },
                { provide: ProjectService, useValue: mockProjectService },
                provideHttpClient(withInterceptorsFromDi()),
                provideHttpClientTesting(),
            ],
        }).compileComponents();
    });

    beforeEach(() => {
        fixture = TestBed.createComponent(SystemRobotAccountsComponent);
        component = fixture.componentInstance;
        fixture.detectChanges();
    });

    it('should create', () => {
        expect(component).toBeTruthy();
    });
    it('should render robot list', async () => {
        fixture.autoDetectChanges();
        await fixture.whenStable();
        const rows = fixture.nativeElement.querySelectorAll('clr-dg-row');
        expect(rows.length).toEqual(3);
    });
    it('should continue searching after an HTTP error', fakeAsync(() => {
        const robotService = TestBed.inject(RobotService);
        const msgHandler = TestBed.inject(MessageHandlerService);
        const handleErrorSpy = spyOn(msgHandler, 'handleError');
        const listSpy = spyOn(robotService, 'ListRobotResponse').and.callFake(
            (params: RobotService.ListRobotParams) => {
                if (params?.q?.includes('fail')) {
                    return throwError(
                        () =>
                            new HttpErrorResponse({
                                status: 500,
                                statusText: 'Internal Server Error',
                            })
                    );
                }
                return of(
                    new HttpResponse<Array<Robot>>({
                        headers: new HttpHeaders({ 'x-total-count': '1' }),
                        body: [robot1],
                    })
                );
            }
        );

        component.filterComponent.filterTerms.next('fail');
        tick(500);
        expect(handleErrorSpy).toHaveBeenCalledTimes(1);
        expect(component.loading).toBeFalse();

        component.filterComponent.filterTerms.next('recover');
        tick(500);
        expect(listSpy).toHaveBeenCalledWith(
            jasmine.objectContaining({
                q: encodeURIComponent('name=~recover'),
            })
        );
        expect(component.total).toEqual(1);
        expect(component.robots).toEqual([robot1]);
    }));
});
