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
    TestBed,
    ComponentFixtureAutoDetect,
} from '@angular/core/testing';
import { TranslateService } from '@ngx-translate/core';
import { ListProjectComponent } from './list-project.component';
import { CUSTOM_ELEMENTS_SCHEMA, ChangeDetectorRef } from '@angular/core';
import { SessionService } from '../../../../shared/services/session.service';
import { AppConfigService } from '../../../../services/app-config.service';
import { SearchTriggerService } from '../../../../shared/components/global-search/search-trigger.service';
import { MessageHandlerService } from '../../../../shared/services/message-handler.service';
import { StatisticHandler } from '../statictics/statistic-handler.service';
import { of } from 'rxjs';
import { delay } from 'rxjs/operators';
import { ProjectService } from '../../../../shared/services';
import { OperationService } from '../../../../shared/components/operation/operation.service';
import { ConfirmationDialogService } from '../../../global-confirmation-dialog/confirmation-dialog.service';
import { SharedTestingModule } from '../../../../shared/shared.module';
describe('ListProjectComponent', () => {
    let component: ListProjectComponent;
    let fixture: ComponentFixture<ListProjectComponent>;
    const mockProjectService = {
        listProjects: () => {
            return of({
                body: [],
            }).pipe(delay(0));
        },
    };
    const mockSessionService = {
        getCurrentUser: () => {
            return false;
        },
    };
    const mockAppConfigService = {
        getConfig: () => {
            return {
                project_creation_restriction: '',
                with_chartmuseum: '',
            };
        },
    };
    const mockSearchTriggerService = {
        closeSearch: () => {},
    };
    const mockStatisticHandler = {
        handleError: () => {},
    };
    const mockMessageHandlerService = {
        refresh: () => {},
        showSuccess: () => {},
    };
    const mockConfirmationDialogService = {
        confirmationConfirm$: of({
            state: '',
            data: [],
        }),
    };
    const mockOperationService = {
        publishInfo$: () => {},
    };
    beforeEach(() => {
        TestBed.configureTestingModule({
            schemas: [CUSTOM_ELEMENTS_SCHEMA],
            imports: [SharedTestingModule],
            declarations: [ListProjectComponent],
            providers: [
                TranslateService,
                ChangeDetectorRef,
                { provide: ProjectService, useValue: mockProjectService },
                { provide: SessionService, useValue: mockSessionService },
                { provide: AppConfigService, useValue: mockAppConfigService },
                {
                    provide: SearchTriggerService,
                    useValue: mockSearchTriggerService,
                },
                {
                    provide: MessageHandlerService,
                    useValue: mockMessageHandlerService,
                },
                { provide: StatisticHandler, useValue: mockStatisticHandler },
                {
                    provide: ConfirmationDialogService,
                    useValue: mockConfirmationDialogService,
                },
                { provide: OperationService, useValue: mockOperationService },
                { provide: ComponentFixtureAutoDetect, useValue: true },
            ],
        }).compileComponents();
    });

    beforeEach(() => {
        fixture = TestBed.createComponent(ListProjectComponent);
        component = fixture.componentInstance;
        fixture.detectChanges();
    });
    let originalTimeout;
    beforeEach(function () {
        originalTimeout = jasmine.DEFAULT_TIMEOUT_INTERVAL;
        jasmine.DEFAULT_TIMEOUT_INTERVAL = 100000;
    });

    afterEach(function () {
        jasmine.DEFAULT_TIMEOUT_INTERVAL = originalTimeout;
    });

    it('should create', () => {
        expect(component).toBeTruthy();
    });

    it('should request internal projects via auth_only when filteredType is internal', () => {
        const spy = spyOn(
            (component as any).proService,
            'listProjects'
        ).and.returnValue(of({ body: [] }));
        const cases = [
            { filteredType: 1, expected: 0 },
            { filteredType: 2, expected: 'auth_only' },
            { filteredType: 3, expected: 1 },
        ];
        for (const tc of cases) {
            component.filteredType = tc.filteredType;
            component.clrLoad({
                page: { from: 0, to: 9, size: 10 },
            } as any);
            const args = spy.calls.mostRecent().args;
            expect(args[1]).toEqual(tc.expected);
            expect(args[2]).toEqual(1);
            expect(args[3]).toEqual(10);
        }
    });

    it('should display AUTH_ONLY label for auth_only projects', async () => {
        await fixture.whenStable(); // let initial clrLoad complete
        component.projects = [
            {
                project_id: 1,
                name: 'authonly-project',
                metadata: { public: 'auth_only' },
            } as any,
        ];
        fixture.detectChanges();
        const cells: NodeListOf<HTMLElement> =
            fixture.nativeElement.querySelectorAll('clr-dg-cell');
        const cellTexts = Array.from(cells).map(c => c.textContent.trim());
        expect(cellTexts).toContain('PROJECT.AUTH_ONLY');
    });

    it('should display PUBLIC label for public projects', async () => {
        await fixture.whenStable();
        component.projects = [
            {
                project_id: 2,
                name: 'public-project',
                metadata: { public: 'true' },
            } as any,
        ];
        fixture.detectChanges();
        const cells: NodeListOf<HTMLElement> =
            fixture.nativeElement.querySelectorAll('clr-dg-cell');
        const cellTexts = Array.from(cells).map(c => c.textContent.trim());
        expect(cellTexts).toContain('PROJECT.PUBLIC');
    });

    it('should display PRIVATE label for private projects', async () => {
        await fixture.whenStable();
        component.projects = [
            {
                project_id: 3,
                name: 'private-project',
                metadata: { public: 'false' },
            } as any,
        ];
        fixture.detectChanges();
        const cells: NodeListOf<HTMLElement> =
            fixture.nativeElement.querySelectorAll('clr-dg-cell');
        const cellTexts = Array.from(cells).map(c => c.textContent.trim());
        expect(cellTexts).toContain('PROJECT.PRIVATE');
    });
});
