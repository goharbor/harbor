import unittest
from contextlib import ExitStack, contextmanager

from testutils import created_project, created_role, created_user
from library.base import Base, Credential
from library.project import Project
from v2_swagger_client import Access, Role, RoleCreate, RolePermission
from v2_swagger_client.rest import ApiException


class TestCustomRole(unittest.TestCase):
    def setUp(self):
        self.roles = Base(api_type="role", debug=False).client
        self.projects = Project()

    @contextmanager
    def assert_api_error(self, status):
        with self.assertRaises(ApiException) as error:
            yield
        self.assertEqual(status, error.exception.status)

    def test_project_admin_can_read_but_cannot_manage_roles(self):
        password = "Test1@34"
        with created_user(password) as (user_id, username), \
                created_project(user_id=user_id, member_role_id=self.projects.get_member_role_id("admin")), \
                created_role(self.roles, [Access(resource="member", action="list")]) as role:
            user = Credential("basic_auth", username, password)
            user_roles = Base(api_type="role", credential=user, debug=False).client
            listed = user_roles.list_role(q="name=" + role.name)
            self.assertEqual([role.id], [entry.id for entry in listed])
            definition = user_roles.get_role_by_id(role.id)
            self.assertFalse(definition.is_builtin)
            access = definition.permissions[0].access
            self.assertEqual([("member", "list")], [(a.resource, a.action) for a in access])

            with self.assert_api_error(403):
                user_roles.create_role(RoleCreate(name=role.name + "-copy", permissions=definition.permissions))
            with self.assert_api_error(403):
                user_roles.update_role(role.id, definition)
            with self.assert_api_error(403):
                user_roles.delete_role(role.id)

    def test_user_permissions_follow_role_changes(self):
        member_list = Access(resource="member", action="list")
        repo_list = Access(resource="repository", action="list")
        password = "Test1@34"
        private = {"public": "false"}
        with ExitStack() as fixtures:
            role = fixtures.enter_context(created_role(self.roles, [member_list], _teardown=True))
            user_id, username = fixtures.enter_context(created_user(password))
            admin_id, admin_name = fixtures.enter_context(created_user(password))
            admin_role_id = self.projects.get_member_role_id("admin")
            project_id, project_name = fixtures.enter_context(
                created_project(metadata=private, user_id=admin_id, member_role_id=admin_role_id))
            other_id, _ = fixtures.enter_context(created_project(metadata=private))

            project_admin = Project(username=admin_name, password=password)
            user = Credential("basic_auth", username, password)
            members = Base(api_type="member", credential=user, debug=False).client
            repos = Base(api_type="repository", credential=user, debug=False).client
            member_id = project_admin.add_project_members(project_id, user_id=user_id, member_role_id=role.id)
            try:
                with self.assert_api_error(412):
                    self.roles.delete_role(role.id)
                assigned = project_admin.get_project_member(project_id, member_id)
                self.assertEqual((role.id, role.name), (assigned.role_id, assigned.role_name))
                self.assertIn(username, [m.entity_name for m in members.list_project_members(project_id)])
                with self.assert_api_error(403):
                    members.list_project_members(other_id)
                with self.assert_api_error(403):
                    repos.list_repositories(project_name)

                definition = self.roles.get_role_by_id(role.id)
                definition.permissions[0].access = [repo_list]
                self.roles.update_role(role.id, definition)
                repos.list_repositories(project_name)
                with self.assert_api_error(403):
                    members.list_project_members(project_id)
            finally:
                project_admin.delete_project_member(project_id, member_id)
            with self.assert_api_error(403):
                repos.list_repositories(project_name)

        with self.assert_api_error(404):
            self.roles.get_role_by_id(role.id)

    def test_builtin_role_is_immutable(self):
        guest = self.roles.get_role_by_id(self.projects.get_member_role_id("guest"))
        self.assertTrue(guest.is_builtin)
        permission = RolePermission(kind="project-role", namespace="*",
                                    access=[Access(resource="member", action="list")])
        with self.assert_api_error(403):
            self.roles.update_role(guest.id, Role(permissions=[permission]))
        with self.assert_api_error(403):
            self.roles.delete_role(guest.id)
        self.assertEqual(guest, self.roles.get_role_by_id(guest.id))


if __name__ == "__main__":
    unittest.main()
