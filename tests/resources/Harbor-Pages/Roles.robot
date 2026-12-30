*** Settings ***
Resource  ../Util.robot

*** Keywords ***
Set Up Custom Role Test
    ${name}=  Evaluate  uuid.uuid4().hex[:12]  modules=uuid
    Set Test Variable  ${role_name}  role-${name}
    Set Test Variable  ${project_name}  project-${name}
    Set Test Variable  ${user_name}  user-${name}
    ${auth}=  Evaluate  ($HARBOR_ADMIN, $HARBOR_PASSWORD)
    Set Test Variable  ${role_admin_auth}  ${auth}
    ${locations}=  Create List
    Set Test Variable  ${fixture_locations}  ${locations}
    &{user}=  Create Dictionary  username=${user_name}  realname=${user_name}  email=${user_name}@example.com  password=Test1@34
    Create Role Test Fixture  users  ${user}
    &{metadata}=  Create Dictionary  public=false
    &{project}=  Create Dictionary  project_name=${project_name}  metadata=${metadata}
    Create Role Test Fixture  projects  ${project}

Create Role Test Fixture
    [Arguments]  ${resource}  ${body}
    ${response}=  requests.Post  ${HARBOR_URL}/api/v2.0/${resource}  json=${body}  auth=${role_admin_auth}  verify=${False}
    Should Be Equal As Integers  ${response.status_code}  201
    Append To List  ${fixture_locations}  ${response.headers}[Location]

Tear Down Custom Role Test
    Close All Browsers
    Reverse List  ${fixture_locations}
    FOR  ${location}  IN  @{fixture_locations}
        ${response}=  requests.Delete  ${HARBOR_URL}${location}  auth=${role_admin_auth}  verify=${False}
        Run Keyword And Continue On Failure  Should Be Equal As Integers  ${response.status_code}  200
    END
    IF  '${TEST STATUS}' == 'FAIL'
        ${response}=  requests.Get  ${HARBOR_URL}/api/v2.0/roles  params=q=name=${role_name}  auth=${role_admin_auth}  verify=${False}
        Call Method  ${response}  raise_for_status
        FOR  ${role}  IN  @{response.json()}
            Should Be Equal  ${role}[name]  ${role_name}
            ${response}=  requests.Delete  ${HARBOR_URL}/api/v2.0/roles/${role}[id]  auth=${role_admin_auth}  verify=${False}
            Call Method  ${response}  raise_for_status
        END
    END

Open Roles Page
    Retry Element Click  css=a[href="/harbor/roles"]
    Wait Until Page Contains Element  //roles//button[contains(.,'NEW ROLE')]

Create Custom Role
    [Arguments]  ${name}
    Filter Object  ${name}
    Retry Element Click  //roles//button[contains(.,'NEW ROLE')]
    Retry Text Input  css=add-role input[name="name"]  ${name}
    Retry Element Click  //clr-wizard-button//button[normalize-space(.)='Next']
    Retry Element Click  //add-role//input[@aria-label='Repository List']/parent::clr-checkbox-wrapper
    Retry Element Click  //clr-wizard-button//button[normalize-space(.)='Finish']
    Wait Until Page Contains Element  //roles//clr-dg-cell[normalize-space(.)='${name}']

Open Role Action
    [Arguments]  ${name}  ${action}
    Select Object  ${name}
    Retry Element Click  css=roles clr-dg-action-bar clr-dropdown
    Retry Element Click  //button[span[@id='role-${action}']]

Edit Custom Role
    [Arguments]  ${name}
    Open Role Action  ${name}  edit
    Retry Text Input  css=add-role textarea[name="description"]  Can list repositories and members
    Retry Element Click  //clr-wizard-button//button[normalize-space(.)='Next']
    Checkbox Should Be Selected  //add-role//input[@aria-label='Repository List']
    Retry Element Click  //add-role//input[@aria-label='Project Member List']/parent::clr-checkbox-wrapper
    Retry Element Click  //clr-wizard-button//button[normalize-space(.)='Finish']
    ${row}=  Set Variable  //roles//clr-dg-row[.//clr-dg-cell[normalize-space(.)='${name}']]
    Wait Until Page Contains Element  ${row}//clr-dg-cell[normalize-space(.)='Can list repositories and members']
    Wait Until Page Contains Element  ${row}//button[normalize-space(.)='2 Permissions']
