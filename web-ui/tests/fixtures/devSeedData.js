/**
 * Dev workspace fixtures: canonical seed payload and pure test helpers.
 *
 * Data lives in `./devWorkspaceFixtures.js`; import from here for seeds, e2e, and scripts.
 * These fixtures are test and seed data, not runtime route modules.
 */
export {
  DEV_FIXTURE_PERSONAS,
  getDevSeedData,
  listDevSeedThreadRefViolations,
  listDevSeedInboxSubjectRefViolations,
  mockTopicRefFromThreadId,
  mockTopicRefSuffixFromThreadId,
  buildMockTopicWorkspaceFromThreadWorkspace,
} from "./devWorkspaceFixtures.js";
