import { expect, it } from "vitest";
import { principalGrants } from "../../src/lib/authAdminModel.js";

it("shows the legacy administrator flag when talking to an older core", () => {
  expect(principalGrants({ auth_admin: true })).toEqual(["access.admin"]);
  expect(principalGrants({ auth_admin: true, grants: [] })).toEqual([]);
});
