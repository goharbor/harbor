import unittest

from testutils import ADMIN_CLIENT, created_project, created_role
from library.base import Base, Credential
from library.configurations import Configurations
from library.project import Project
from v2_swagger_client import Access
from v2_swagger_client.rest import ApiException


class TestCustomRoleLDAP(unittest.TestCase):
    def test_custom_role_granted_through_ldap_group(self):
        Configurations().set_configurations_of_ldap(
            ldap_filter="", ldap_group_attribute_name="cn", ldap_group_base_dn="ou=groups,dc=example,dc=com",
            ldap_group_search_filter="objectclass=groupOfNames", ldap_group_search_scope=2, **ADMIN_CLIENT)
        projects = Project()
        roles = Base(api_type="role", debug=False).client
        user = Credential("basic_auth", "dev_user", "zhu88jie")
        members = Base(api_type="member", credential=user, debug=False).client
        repos = Base(api_type="repository", credential=user, debug=False).client
        with created_role(roles, [Access(resource="member", action="list")]) as role, \
                created_project(metadata={"public": "false"}) as (project_id, project_name):
            member_id = projects.add_project_members(
                project_id, member_role_id=role.id, _ldap_group_dn="cn=harbor_dev,ou=groups,dc=example,dc=com")
            assigned = projects.get_project_member(project_id, member_id)
            self.assertEqual((role.id, role.name), (assigned.role_id, assigned.role_name))
            self.assertIn(member_id, [m.id for m in members.list_project_members(project_id)])
            with self.assertRaises(ApiException) as error:
                repos.list_repositories(project_name)
            self.assertEqual(403, error.exception.status)

            projects.delete_project_member(project_id, member_id)
            with self.assertRaises(ApiException) as error:
                members.list_project_members(project_id)
            self.assertEqual(403, error.exception.status)


if __name__ == "__main__":
    unittest.main()
