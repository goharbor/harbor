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

*** Settings ***
Documentation  Harbor BATs
Resource  ../../resources/Util.robot
Resource  ../../resources/Harbor-Pages/Roles.robot
Default Tags  Nightly

*** Variables ***
${HARBOR_URL}  https://${ip}
${SSH_USER}  root
${HARBOR_ADMIN}  admin

*** Test Cases ***
Test Case - Manage And Assign A Custom Role
    [Tags]  custom_role
    [Setup]  Set Up Custom Role Test
    [Teardown]  Tear Down Custom Role Test
    Init Chrome Driver
    Sign In Harbor  ${HARBOR_URL}  ${HARBOR_ADMIN}  ${HARBOR_PASSWORD}
    Open Roles Page
    Create Custom Role  ${role_name}
    Edit Custom Role  ${role_name}

    Navigate To Projects
    Go Into Project  ${project_name}  has_image=${false}
    Switch To Member
    Retry Element Click  ${project_member_add_button_xpath}
    Retry Text Input  ${project_member_add_username_xpath}  ${user_name}
    Retry Element Click  //add-member//label[normalize-space(.)='${role_name}']
    Retry Element Click  ${project_member_add_confirmation_ok_xpath}
    ${member_row}=  Set Variable  //clr-dg-row[.//clr-dg-cell[normalize-space(.)='${user_name}']]
    Wait Until Page Contains Element  ${member_row}//clr-dg-cell[last()][normalize-space(.)='${role_name}']
    Change Member Role  ${user_name}  Developer
    Wait Until Page Contains Element  ${member_row}//clr-dg-cell[last()][normalize-space(.)='Developer']

    Open Roles Page
    Filter Object  ${role_name}
    Open Role Action  ${role_name}  delete
    Retry Element Click  ${delete_btn}
    Wait Until Element Is Visible  //roles//clr-dg-placeholder[contains(., "We couldn't find any roles!")]

Test Case - Create An New User
    [Tags]  create_new_user
    Init Chrome Driver
    ${d}=    Get Current Date    result_format=%m%s
    Sign In Harbor  ${HARBOR_URL}  ${HARBOR_ADMIN}  ${HARBOR_PASSWORD}
    Switch To Configure
    Self Reg Should Be Disabled
    Sleep  1
    Enable Self Reg
    Logout Harbor

    Create An New User  url=${HARBOR_URL}  username=tester${d}  email=tester${d}@harbortest.com  realname=harbortest  newPassword=Test1@34  comment=harbortest
    Close Browser

Test Case - Update User Comment
    [Tags]  update_user_comment
    Init Chrome Driver
    ${d}=    Get Current Date    result_format=%m%s
    Create An New User  url=${HARBOR_URL}  username=tester${d}  email=tester${d}@harbortest.com  realname=harbortest  newPassword=Test1@34  comment=harbortest
    Update User Comment  Test12#4
    Logout Harbor

Test Case - Update Password
    [Tags]  update_password
    Init Chrome Driver
    ${d}=    Get Current Date    result_format=%m%s
    Create An New User  url=${HARBOR_URL}  username=tester${d}  email=tester${d}@harbortest.com  realname=harbortest  newPassword=Test1@34  comment=harbortest
    Change Password  Test1@34  Test12#4
    Logout Harbor
    Sign In Harbor  ${HARBOR_URL}  tester${d}  Test12#4
    Close Browser

Test Case - Delete Multi User
    [Tags]  delete_multi_user
    Init Chrome Driver
    ${d}=   Get Current Date    result_format=%m%s
    Create An New User  ${HARBOR_URL}  deletea${d}  testa${d}@harbortest.com  test${d}  Test1@34  harbor
    Logout Harbor
    Create An New User  ${HARBOR_URL}  deleteb${d}  testb${d}@harbortest.com  test${d}  Test1@34  harbor
    Logout Harbor
    Create An New User  ${HARBOR_URL}  deletec${d}  testc${d}@harbortest.com  test${d}  Test1@34  harbor
    Logout Harbor
    Sign In Harbor  ${HARBOR_URL}  admin  Harbor12345
    Switch To User Tag
    Filter Object  delete
    Multi-delete User  deletea  deleteb  deletec
    # Assert delete
    Delete Success  deletea  deleteb  deletec
    Sleep  1
    Close Browser

Test Case - Edit Self-Registration
    [Tags]  edit_self_registration
    Init Chrome Driver
    Sign In Harbor  ${HARBOR_URL}  ${HARBOR_ADMIN}  ${HARBOR_PASSWORD}
    Disable Self Reg
    Logout Harbor

    Sign Up Should Not Display

    Sign In Harbor  ${HARBOR_URL}  ${HARBOR_ADMIN}  ${HARBOR_PASSWORD}
    Switch To Configure
    Self Reg Should Be Disabled
    Sleep  1

    # Restore setting
    Enable Self Reg
    Close Browser

Test Case - Admin Add New Users
    [Tags]  admin_add_new_users
    Init Chrome Driver
    ${d}=   Get Current Date    result_format=%m%s
    Sign In Harbor  ${HARBOR_URL}  ${HARBOR_ADMIN}  ${HARBOR_PASSWORD}
    # can add a new user when self-reg is enbled
    Switch To Configure
    Self Reg Should Be Enabled
    Switch to User Tag
    Add A New User   username=tester${d}  email=tester${d}@harbortest.com  realname=harbortest  newPassword=Test1@34  comment=harbortest
    # can add a new user when self-reg is disabled
    Switch To Configure
    Self Reg Should Be Enabled
    Sleep  1
    Disable Self Reg
    Self Reg Should Be Disabled
    Switch to User Tag
    Add A New User   username=tester2${d}  email=tester2${d}@harbortest.com  realname=harbortest2  newPassword=Test1@34  comment=harbortest2
    Close Browser
