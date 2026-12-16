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
import { NgModule } from '@angular/core';
import { RouterModule, Routes } from '@angular/router';
import { SharedModule } from '../../../shared/shared.module';
import { MemberComponent } from './member.component';
import { AddMemberComponent } from './add-member/add-member.component';
import { AddGroupComponent } from './add-group/add-group.component';
import { RolePickerComponent } from './role-picker/role-picker.component';

const routes: Routes = [
    {
        path: '',
        component: MemberComponent,
    },
];
@NgModule({
    declarations: [
        MemberComponent,
        AddMemberComponent,
        AddGroupComponent,
        RolePickerComponent,
    ],
    imports: [RouterModule.forChild(routes), SharedModule],
})
export class MemberModule {}
