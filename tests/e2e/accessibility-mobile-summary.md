# SCRUM-79 accessibility and mobile test summary

## Automated Cypress coverage

The `accessibility_mobile.cy.js` spec runs axe-core 4.14 against public patient
pages, signed-in patient pages, the pharmacy dashboard pages, and all admin
dashboard tabs. It fails on serious or critical violations tagged WCAG 2.1 A/AA;
axe's WCAG 2.1 AA rules include text and non-text color contrast. The spec also
checks the first keyboard stop (the visible skip link), activation to `#main`,
and horizontal overflow at a 360 px viewport.

**Execution status: not run.** Cypress dependencies are not installed, the
Docker engine is stopped, and the app is not running on localhost. This session
also has no attached Chrome session or device bridge. The spec defines 22 axe
page checks plus keyboard and 360 px viewport checks, but none of those checks
has produced a pass/fail result yet. Run with the seeded E2E stack using
`tests/e2e/run.sh --spec cypress/e2e/accessibility_mobile.cy.js`, then record
the run date, browser/version, pass/fail counts, and violations here.

## Manual mobile browser results

| Device/browser | Result | Notes |
| --- | --- | --- |
| Android / Chrome | Not run | No Android device, Chrome session, or remote device connection was available. |
| iOS / Safari | Not run | No iOS device, Safari session, or remote device connection was available. |

For each device, exercise search, results, sign-in, holds/profile, and the
pharmacy dashboard if staff credentials are available. Check keyboard or
switch-control focus, zoom/reflow, text contrast, form labels/errors, and
horizontal scrolling. Record device model, OS/browser version, date, and
observed issues in this table after execution.

## SCRUM-79 overall status

**In progress; acceptance criteria are not yet verified.** The checks and
reporting template are implemented, but the “no serious/critical violations”
gate requires a successful Cypress run, and the mobile gate requires recorded
Android Chrome and iOS Safari results. This session could not access those
browsers or run the app stack.
