# Browser UI review

The operator console, service jobs page, API reference, and workflow modeler were exercised in Chromium at 1440×1000 and 390×844 against the live API and database. The browser checks cover request creation and details, invalid request JSON, dialog focus return, navigation, Swagger rendering, modeler editing and history, and mobile viewport fit and palette hit testing.

The review identified and fixed a React Flow canvas escaping its detail-panel bounds and intercepting dialog actions, focus returning to the wrong element after dialogs close, clipped mobile navigation, and the modeler palette being covered by the canvas. BPMN boundary events and gateways now use distinct shapes and labels, and long gateway labels wrap. Jobs tables use an internal horizontal scrolling container on narrow screens.

The modeler acceptance flow creates and deploys a renamed graph, verifies request completion through the API, then imports BPMN, edits a property, exports and reimports JSON, and validates and deploys the result. Round-trip checks retain nested scopes and interrupt configuration, as well as editor-preserved extension fields. The backend validator rejects unknown graph fields at deployment validation.

Run `nix develop -c bash tools/verification/browser.sh` to repeat the browser acceptance scenarios against a disposable database. Captured screenshots and walkthrough recordings are written under the ignored `.orqflow/evidence/` directory; Playwright diagnostics are kept under `.orqflow/playwright/`.
