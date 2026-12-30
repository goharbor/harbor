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
import { Component, Input, OnChanges } from '@angular/core';
import {
    AbstractControl,
    ControlValueAccessor,
    NG_VALIDATORS,
    NG_VALUE_ACCESSOR,
    ValidationErrors,
    Validator,
} from '@angular/forms';
import { RoleGroup, roleDisplayName } from '../../../../shared/units/role-util';

@Component({
    selector: 'hbr-role-picker',
    templateUrl: './role-picker.component.html',
    styleUrls: ['./role-picker.component.scss'],
    standalone: false,
    providers: [
        {
            provide: NG_VALUE_ACCESSOR,
            useExisting: RolePickerComponent,
            multi: true,
        },
        {
            provide: NG_VALIDATORS,
            useExisting: RolePickerComponent,
            multi: true,
        },
    ],
})
export class RolePickerComponent
    implements ControlValueAccessor, Validator, OnChanges
{
    @Input() roleGroups: RoleGroup[] | null = null;
    @Input({ required: true }) idPrefix: string;

    readonly roleDisplayName = roleDisplayName;
    roleId: number | null = null;
    disabled = false;
    onTouched = () => {};
    private onChange: (roleId: number) => void = () => {};
    private onValidatorChange = () => {};

    selectRole(roleId: number): void {
        this.roleId = roleId;
        this.onChange(roleId);
    }

    writeValue(roleId: number | null): void {
        this.roleId = roleId;
    }

    registerOnChange(fn: (roleId: number) => void): void {
        this.onChange = fn;
    }

    registerOnTouched(fn: () => void): void {
        this.onTouched = fn;
    }

    setDisabledState(disabled: boolean): void {
        this.disabled = disabled;
    }

    validate(control: AbstractControl): ValidationErrors | null {
        const available = this.roleGroups?.some(group =>
            group.roles.some(role => role.id === control.value)
        );
        return available ? null : { unavailableRole: true };
    }

    registerOnValidatorChange(fn: () => void): void {
        this.onValidatorChange = fn;
    }

    ngOnChanges(): void {
        this.onValidatorChange();
    }
}
