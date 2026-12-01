# Test Summary Report (SCRUM-76)

| Field | Value |
|---|---|
| Branch | `docs/SCRUM-76-test-summary-report` |
| PR title | `docs: add test summary report (SCRUM-76)` |
| Evidence baseline | Repository records available at this branch's HEAD; no new test run was performed for this documentation change. |
| Overall disposition | **Not release-qualified.** Recorded test assets and selected results exist, but multiple test levels remain pending and complete executed-test traceability cannot be established from repository evidence. |

## Scope and baseline

There is no standalone SRS file in the repository. [The test plan](test-plan.md#71-test-case-register) defines 24 provisional baseline requirements (`SRS-F-01`–`18`, `SRS-NFR-01`–`06`) and maps each to one or more test case IDs (`TC-001`–`042`). Its own note says formal SRS identifiers supersede this baseline. [UAT](uat.md) cites an external SCRUM-80 SRS and includes additional `FR`/`NFR` identifiers; those source requirements are not fully reconciled with the provisional matrix. This report therefore records baseline mappings and separately calls out external-SRS gaps rather than treating provisional coverage as proof of formal-SRS completion.

The test plan's automation inventory is a project record, not a run artifact for this branch. Counts and percentages below are only those explicitly recorded in the referenced documents. A test file or CI job definition alone is not counted as a passing execution.

## Results by test level

| Level | Recorded result | Disposition |
|---|---|---|
| Unit | Broad Go, web and Worker unit-test suites are present and CI is configured to run them. The documented quantitative snapshots are Catalog, Stock Sync and User Profile coverage below; the repository does not include a current full-suite run log or commit-specific pass count. | **Execution not evidenced at this baseline**; automated tests exist. |
| Integration | Saga integration and Compose integration tests are recorded as automated for search/availability, reservation, expiry, watchlist and feedback paths. Postgres/RabbitMQ adapter integration tests also exist. No complete current run artifact or overall pass count is committed. | **Partial recorded coverage**; full-suite outcome unavailable. |
| E2E | Cypress journeys exist for reserve/collect, rejected/expired holds, pharmacy onboarding and mobile/accessibility. The repository has no complete Cypress run report. | **Not evidenced as executed** in the available results. |
| Load | Search: 18 Nov 2026, Kubernetes production overlay on laptop/k3d, 100 VUs for 2 minutes, while both Traefik pods were deleted. 6,976 requests; 0% failed; p50 10 ms, p95 14 ms, max 121 ms; 0% degraded answers. Recorded thresholds passed: p95 <2 s, failed rate <1%, checks >99%. | **Pass for this search profile only.** Reservation burst has no recorded run; Compose search is pending. |
| Accessibility | Patient component-level axe unit coverage is recorded as partial in the test plan. The 22-page Cypress axe/mobile spec explicitly says **not run**; manual Android Chrome and iOS Safari checks are also not run. | **Not qualified**; browser and manual acceptance remain open. |
| UAT | Participant/session table, result table and sign-off records remain `PENDING`; several stories are `NOT TESTED` due to missing UI or seed data. | **Not run / no acceptance sign-off.** |

## Code coverage

The recorded SCRUM-113 snapshot used `GOWORK=off go test -race -count=1 -cover ./...`. Domain + app is the repository coverage-gate measure in this report.

| Service | Domain + app | Internal packages | Whole module |
|---|---:|---:|---:|
| Catalog | 100% | 57.8% | 49.7% |
| Stock Sync | 98.3% | 77.2% | 66.6% |
| User Profile | 97.7% | 73.5% | 49.6% |

These are historical, service-scoped results, not a current all-repository coverage total. The test plan records that the 65% domain + app gate passed for these services, which were report-only in that gate at the time. It does not provide a current aggregate coverage figure or fresh run artifact. Coverage is not available here for every service, web app, or Worker.

## Mutation results

Gremlins results recorded in the test plan:

| Package | Killed | Lived | Not covered | Efficacy | Mutant coverage | Statement coverage |
|---|---:|---:|---:|---:|---:|---:|
| Ranking domain | 55 | 0 | 0 | 100% | 100% | 100% |
| Inventory domain | 36 | 0 | 0 | 100% | 100% | 100% |
| Inventory app | 21 | 0 | 0 | 100% | 100% | 100% |
| Holds domain | 20 | 1 | 13 | 95.2% | 61.8% | 100% |
| Holds app | 57 | 1 | 1 | 98.3% | 98.3% | 97.5% |

The documented combined efficacy is Inventory 100% (57/57 killed) and Holds 97.5% (77 killed, 2 lived). The two lived Holds mutants are documented as equivalent; the 13 uncovered Holds-domain checks are attributed to Go coverage instrumentation for tagless `switch` cases and are described as exercised by table tests. These results are dated 30 Oct and 12 Nov 2026; they are not a fresh run for this report.

## Open defects and readiness issues

The UAT defect log contains no entries, and no Jira defect keys are recorded in the available result tables. This means **no open defect is documented**, not that a defect triage confirmed zero open defects.

Documented unverified readiness issues include: no confirmed qualifying substitute seed pair; no patient price-sort control; missing participant feedback form; pharmacy participant registration flow not confirmed; batch-expiry UI/flow not confirmed; admin approval and suspicious-price review flows not confirmed; and incomplete pharmacy-dashboard accessibility/UAT. These are UAT readiness gaps, not assigned defects in the current log. Reservation-burst load, full browser accessibility, manual mobile checks and participant UAT also remain without results.

## Traceability matrix: repository baseline

All 24 provisional requirements have a test-case mapping in the test plan. `Mapped` means a case is assigned; `partial` means the recorded automation inventory explicitly marks the relevant area partial; `run evidence missing` means this repository snapshot does not record a verifiable result for that requirement. No row should be read as a pass solely because a test exists.

| Requirement | Test case mapping | Recorded execution status |
|---|---|---|
| SRS-F-01 | TC-001, TC-002 | TC-001 automated in Compose; no commit-specific run artifact. TC-002 run result not recorded. |
| SRS-F-02 | TC-003, TC-004 | TC-003 automated in Compose; TC-004 run result not recorded. |
| SRS-F-03 | TC-005, TC-006 | Tests specified; executed result not recorded. |
| SRS-F-04 | TC-007, TC-008 | Ranking decision-table and paid-placement invariant unit tests are recorded as executed; Ranking domain mutation run also recorded. |
| SRS-F-05 | TC-009 | E2E/UAT/accessibility result not recorded. |
| SRS-F-06 | TC-010, TC-011 | Gateway quantity-boundary unit test, expiry boundary unit tests, saga integration and Compose automation recorded; no full current run artifact. |
| SRS-F-07 | TC-012, TC-013 | Inventory concurrent-hold integration and duplicate-event unit/integration evidence recorded; reservation load run pending. |
| SRS-F-08 | TC-014 | Holds domain/app unit evidence checks invalid and repeated collection; full E2E and participant results are not recorded. |
| SRS-F-09 | TC-015, TC-016 | Expiry/cancel unit and saga integration evidence recorded, including repeated calls and stock release. |
| SRS-F-10 | TC-017, TC-018 | Test cases mapped; execution result not recorded. |
| SRS-F-11 | TC-019, TC-020 | Test cases mapped; execution result not recorded. |
| SRS-F-12 | TC-021, TC-022 | Unit decision-table tests specified; participant flow/qualifying seed not ready and E2E/UAT not tested. |
| SRS-F-13 | TC-023, TC-024 | Watchlist lifecycle unit and Postgres integration evidence, plus Compose restock-alert automation, are recorded; participant result pending. |
| SRS-F-14 | TC-025, TC-026, TC-041, TC-042 | Pharmacy approval/rejection automation described; dashboard stock TC-026 and pharmacy accessibility TC-038 were noted as not yet covered in the plan. |
| SRS-F-15 | TC-027, TC-028 | Authentication state unit tests and partial role/authorization unit tests are recorded. |
| SRS-F-16 | TC-029, TC-030 | Partial gateway validation and gRPC-to-HTTP mapping/client-factory unit results are recorded; complete REST/gRPC contract result unavailable. |
| SRS-F-17 | TC-031, TC-032 | Messaging retry/dedupe unit tests and saga RabbitMQ contract/replay integration evidence are recorded. |
| SRS-F-18 | TC-033 | Feedback service unit and Compose integration evidence are recorded; UAT pending. |
| SRS-NFR-01 | TC-012, TC-013, TC-031 | Concurrent inventory and idempotent saga tests are recorded; Inventory mutation testing killed all 57 mutants. Reservation load profile remains pending. |
| SRS-NFR-02 | TC-034 | Test case mapped; execution result not recorded. |
| SRS-NFR-03 | TC-035, TC-036 | Search load profile passed as above; reservation load has no result. |
| SRS-NFR-04 | TC-037, TC-038 | Patient component checks partial; Cypress/mobile checks not run; pharmacy accessibility not covered in the recorded automation inventory. |
| SRS-NFR-05 | TC-039 | Migration integration tests are recorded as executed (ordered, once-only, rollback, concurrent replicas); broader public contract compatibility result is not recorded. |
| SRS-NFR-06 | TC-040 | Test case mapped; execution result not recorded. |

### External SRS alignment gaps

The external SCRUM-80 UAT baseline adds or groups formal `FR`/`NFR` identifiers beyond the provisional matrix. The UAT document maps them to cases, but its result table remains pending or not tested. In particular, FR-06 (price sorting), FR-16 (suspicious-price review), FR-17–FR-19 (batch expiry), NFR-05 (mobile), and NFR-07 (all requirements have tests) have no executed test result recorded; FR-05 alternatives and FR-09 pharmacy registration are also marked not ready/not tested. Other mapped UAT stories (FR-01–04, FR-07–15, FR-20–25, FR-22–23 and NFR-01–04/06) still lack participant sign-off, and several require a formal ID-by-ID reconciliation against the external SRS.

**Traceability exit criterion:** the provisional baseline is fully mapped to test IDs, but the “every formal SRS requirement maps to at least one executed test” criterion is **not demonstrated**: the formal SRS is not checked in, the two ID baselines are not reconciled, and multiple mapped cases lack execution evidence. The full formal-SRS exit gate remains open.

## Evidence sources

- [Test plan and case register](test-plan.md)
- [UAT readiness, results, defects and traceability](uat.md)
- [BDD feature scenarios and requirement mapping](../tests/features/README.md)
- [Integration suite and reservation saga scenarios](../tests/integration/README.md)
- [k6 profiles and thresholds](../tests/load/README.md)
- [Search load run results](../tests/load/results/search.md)
- [Accessibility/mobile run status](../tests/e2e/accessibility-mobile-summary.md)
- [CI test job definitions](../.github/workflows/ci.yml)
