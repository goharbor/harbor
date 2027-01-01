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
import { of } from 'rxjs';
import { AppConfigService } from '../../../../services/app-config.service';
import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';
import { SharedTestingModule } from '../../../../shared/shared.module';
import { AddGroupComponent } from './add-group.component';
import { MemberService } from 'ng-swagger-gen/services/member.service';
import { RolePickerComponent } from '../role-picker/role-picker.component';
import { groupRoles } from '../../../../shared/units/role-util';

describe('AddHttpAuthGroupComponent', () => {
    let component: AddGroupComponent;
    let fixture: ComponentFixture<AddGroupComponent>;
    let fakeAppConfigService = {
        isLdapMode: function () {
            return true;
        },
    };

    let fakeMemberService = {
        listProjectMembers: function () {
            return of(null);
        },
    };

    beforeEach(async () => {
        await TestBed.configureTestingModule({
            declarations: [AddGroupComponent, RolePickerComponent],
            schemas: [CUSTOM_ELEMENTS_SCHEMA],
            imports: [SharedTestingModule],
            providers: [
                TranslateService,
                { provide: AppConfigService, useValue: fakeAppConfigService },
                { provide: MemberService, useValue: fakeMemberService },
            ],
        }).compileComponents();
    });

    beforeEach(() => {
        fixture = TestBed.createComponent(AddGroupComponent);
        component = fixture.componentInstance;
        fixture.detectChanges();
    });

    it('should create', () => {
        expect(component).toBeTruthy();
    });

    it('resets the shared role picker when the group dialog reopens', async () => {
        const admin = { id: 1, name: 'projectAdmin', is_builtin: true };
        const custom = {
            id: 10,
            name: 'MEMBER.PROJECT_ADMIN',
            is_builtin: false,
        };
        const translate = TestBed.inject(TranslateService);
        translate.setTranslation('en', {
            MEMBER: { PROJECT_ADMIN: 'Project Admin' },
        });
        translate.use('en');
        component.roleGroups = groupRoles([custom, admin]);
        component.addGroupOpened = true;
        fixture.autoDetectChanges();
        await fixture.whenStable();

        const picker = fixture.nativeElement.querySelector('.role-radio-list');
        const [builtinGroup, customGroup] = picker.querySelectorAll('fieldset');
        expect(builtinGroup.querySelector('legend').textContent.trim()).toBe(
            'MEMBER.BUILT_IN_ROLES'
        );
        expect(customGroup.querySelector('legend').textContent.trim()).toBe(
            'MEMBER.CUSTOM_ROLES'
        );
        expect(builtinGroup.querySelector('label').textContent.trim()).toBe(
            'Project Admin'
        );
        expect(customGroup.querySelector('label').textContent.trim()).toBe(
            custom.name
        );
        const adminRadio = builtinGroup.querySelector('input');
        expect(adminRadio.checked).toBeTrue();
        expect(component.currentForm.controls.member_role.valid).toBeTrue();

        customGroup.querySelector('input').click();
        expect(component.roleId).toBe(custom.id);
        expect(adminRadio.checked).toBeFalse();
        component.onCancel();
        fixture.detectChanges();
        await fixture.whenStable();
        component.openAddGroupModal();
        fixture.detectChanges();
        await fixture.whenStable();
        expect(component.roleId).toBe(admin.id);
        expect(
            fixture.nativeElement.querySelector('#add-group-role-1').checked
        ).toBeTrue();
        expect(
            fixture.nativeElement.querySelector('#add-group-role-10').checked
        ).toBeFalse();
    });
});
