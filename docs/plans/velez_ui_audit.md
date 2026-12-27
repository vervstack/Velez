# Velez UI Consistency Audit (automated, codex read-only)

## Audit scope

This is a read-only snapshot of the files inspected on disk. The listed concurrent edits may change individual findings and line numbers. No repository files or Git state were changed. I did not run the UI, so spacing and interaction observations below are based on source and CSS, not visual verification.

The governing rule is explicit: one Velez installation is one environment; UI requests should omit `environment`, while proto fields and environment RPCs remain for compatibility. See `docs/product-rules/ui-pages.md:18`.

## 1. Environment removal

Paths below are relative to `/Users/alexbukov/verv/Velez/pkg/web/Velez-UI/`.

### Store and request consumers

Remove or adapt the store in `pkg/web/Velez-UI/src/app/hooks/environment/Environment.ts:7`, including its `PROD` default. Direct production consumers are:

- `src/processes/api/{service,velez,verv_api}.ts` — notably `velez.ts` repeatedly injects the selected environment into requests.
- `src/model/smerds/Smerds.ts`
- `src/pages/networks/NetworksPage.tsx`
- `src/pages/services/parts/FinishOnboardingButton/FinishOnboardingButton.tsx`
- `src/pages/service/{DindServicePage,WebServerServicePage}.tsx`
- `src/pages/service/widgets/WebServerConfigs.tsx`
- `src/widgets/service/{ResourcesSection/ResourcesSection,Vervonomicon/Vervonomicon,CronsSection/CronsSection}.tsx`
- `src/dialogs/{CreateNetworkDialog/CreateNetworkDialog,AttachContainerDialog/AttachContainerDialog,ServiceProxyDialog/ServiceProxyDialog}.tsx`
- `src/dialogs/CreateServiceDialog/components/{NetworkGroupList/NetworkGroupList,AdoptForm/AdoptForm}.tsx`

Also update associated tests: `src/app/hooks/environment/Environment.test.ts`, `src/pages/networks/NetworksPage.test.tsx`, `src/dialogs/CreateNetworkDialog/CreateNetworkDialog.test.tsx`, and the `ResourcesSection` and `Vervonomicon` tests.

**Couplings that need more than removing a field:**

- `pkg/web/Velez-UI/src/processes/queries/crons.ts:9` disables queries when environment is empty; `pkg/web/Velez-UI/src/widgets/service/CronsSection/CronsSection.tsx:34` disables Add. Update query keys and invalidation together, including `pkg/web/Velez-UI/src/dialogs/AcmeCertsDialog/AcmeCertsDialog.tsx:33`.
- `pkg/web/Velez-UI/src/pages/service/WebServerServicePage.tsx:28` disables Certs, and `pkg/web/Velez-UI/src/pages/service/widgets/WebServerConfigs.tsx:186` disables Proxy, when environment is empty.
- Check `src/processes/queries/{services,networks,dinds}.ts` and `src/processes/api/networks.ts`: environment is part of request arguments, cache keys or invalidation. Follow the prop chain through `src/pages/service/widgets/Dind{CertificateSection,ExposureSection,ContainersTab}.tsx`, `src/dialogs/IssueDindCertificateDialog/IssueDindCertificateDialog.tsx`, `src/processes/dindBundleDownload.ts`, `src/dialogs/WebServerProxyDialog/{WebServerProxyDialog,useProxySubmit}.tsx`, and `src/processes/webServerProxy.ts`.
- VCN/onboarding groups preserve a candidate or group environment: `src/widgets/AvailableOnboardings/AvailableOnboardings.tsx`, `src/pages/services/parts/ContainerCard/ContainerCard.tsx`, `src/pages/webservers/WebServersPage.tsx`, `src/dialogs/CreateServiceDialog/openOnboardDialog.tsx`, `components/{NetworkGroupList/NetworkGroupList,AdoptForm/AdoptForm}.tsx`, and `processes/{onboardContext,webServerOnboardContext,buildPreviewRequest,buildRegisterContainerRequest}.ts`. Preserve group and network selection while removing environment propagation.
- `pkg/web/Velez-UI/src/pages/haproxy/components/HaproxyInstanceDetail/PostgresDetail.tsx:20` has a separate `PROD` fallback and filters PG backends by environment. HAProxy creation also copies environment in `src/dialogs/CreateHaproxyInstanceDialog/{PostgresScreen/PgBackendEditor/PgBackendEditor,CouchdbScreen/CouchdbEditor/CouchdbEditor}.tsx`; the CouchDB editor displays it in option labels.

### Pickers and free-text fields

**Environment `Dropdown`, backed by `ListEnvironmentsQuery`:**

- `src/dialogs/CreateServiceDialog/screens/CouchdbScreen/CouchdbScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/PostgresScreen/PostgresScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/RegistryScreen/RegistryScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/S3Screen/components/CreateS3InstanceForm/CreateS3InstanceForm.tsx`
- `src/dialogs/CreateServiceDialog/screens/WebServerScreen/WebServerScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerDetailsStep.tsx` — also displays the selected candidate’s environment.

**Free-text environment `Input`:**

- `src/dialogs/CreateServiceDialog/screens/RunnerScreen/RunnerScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/DindScreen/components/CreateDindDialogForm/CreateDindDialogForm.tsx`
- `src/widgets/CreateDindForm/CreateDindForm.tsx`
- `src/pages/dms/components/CreateDmsDialog/CreateDmsDialog.tsx`

Update the matching builders under `src/dialogs/CreateServiceDialog/screens/{CouchdbScreen,PostgresScreen,RegistryScreen,RunnerScreen,S3Screen}/processes/`, `src/widgets/CreateDindForm/processes/buildCreateDindRequest.ts`, and the onboarding context/builders listed above. Update the screen tests that mock `ListEnvironmentsQuery`. **Environment variables are a different feature**; do not remove the variable editors in Deploy or Cron.

### Settings, labels and columns

- Remove settings integration in `src/pages/settings/SettingsPage.tsx`, `src/widgets/settings/EnvironmentsSettings/` and `src/dialogs/Environment{Create,Manage,Delete}Dialog/`, including their tests. Remove unused UI query/mutation hooks from `pkg/web/Velez-UI/src/processes/queries/control_plane.ts:31`; retain backend RPC/proto compatibility.
- Environment list columns remain in `src/pages/{postgres/PostgresPage.tsx,postgres/components/PgInstanceRow/PgInstanceRow.tsx,haproxy/HaproxyPage.tsx,haproxy/components/HaproxyInstanceRow/HaproxyInstanceRow.tsx,container-registry/components/RegistryInstanceRow/RegistryInstanceRow.tsx,s3/components/S3InstanceRow/S3InstanceRow.tsx,webservers/WebServersPage.tsx,webservers/components/WebServerInstanceRow/WebServerInstanceRow.tsx,couchdb/CouchdbPage.tsx,dms/DmsPage.tsx}`. Check corresponding page column definitions and skeletons when changing rows.
- Other visible labels: `src/pages/dms/DmsServicePage.tsx`, `src/widgets/AvailableOnboardings/AvailableOnboardings.tsx`, `src/widgets/service/Vervonomicon/Vervonomicon.tsx`, and the WebServer onboarding step. The latter Vervonomicon field should be checked semantically before removal: it comes from documentation metadata.
- `src/pages/networks/NetworksPage.tsx:116` says “in this environment”; change the empty-state wording as part of removal.

Several PG, S3, CouchDB, HAProxy and VCN files above overlap the stated concurrent work; re-read them before editing.

## 2. Ports

| Component | Role and API | Direct production callers |
|---|---|---|
| `pkg/web/Velez-UI/src/widgets/PortExposure/PortExposure.tsx:8` | One optional published host port; `isExposed`, string `value`, disabled, exposure/value/validity callbacks. Uses `PortInput`. | CreateService `PostgresScreen`, `CouchdbScreen`, `RegistryScreen`, `S3Screen/components/CreateS3InstanceForm`; `CreateHaproxyInstanceDialog/InstanceScreen`. |
| `pkg/web/Velez-UI/src/widgets/PortsWidget.tsx:9` | Editable list of service→host mappings; `ports`, optional `onChange`, `isRunning`, invalidity callback. Uses `PortMapping`. | `src/widgets/deploy/DeployWidget.tsx`. It currently mutates the incoming `ports` array and entries. |
| `pkg/web/Velez-UI/src/components/smerd/PortMapping.tsx:10` | One editable service/host pair, optional running link and host validity/error. | `PortsWidget` only. |
| `pkg/web/Velez-UI/src/dialogs/CreateServiceDialog/components/PortMappingTable/PortMappingTable.tsx:11` | Adoption editor: existing container port and host, export checkbox, new host; `rows`, `hasVolumes`, `isInvalid`, row and per-port validity callbacks. | `CreateServiceDialog/components/AdoptForm/AdoptForm.tsx`. |
| `pkg/web/Velez-UI/src/components/base/PortInput.tsx:10` | Single **host** port, nullable numeric value; checks configured pool and availability, supports current occupied port. | `PortExposure`, `PortMapping`, `PortMappingTable`, `WebServerScreen`, `PluginManageDialog/plugins/screens/StatefullPgSettingsScreen`. |
| `pkg/web/Velez-UI/src/widgets/DindPortRangesEditor/DindPortRangesEditor.tsx:8` | DinD 1:1 ports/ranges; `rows`, `onChange`, `disabled`. | `CreateDindDialogForm`, `DindExposureSection`. |
| `pkg/web/Velez-UI/src/processes/mappings/ports.ts:1` | Read-only `formatPortMapping(containerPort, hostPort)`. | `PgInstanceRow`, `CouchdbPage`, `PgConnectionSection`, `CouchdbConnectionSection`. |

**Recommendation:** make one shared mapping editor from `PortsWidget` and `PortMappingTable`, with modes for editable mappings and adoption’s existing-host/export columns; migrate `DeployWidget` and `AdoptForm`. Keep `PortInput` as the host-port atom and `PortExposure` as its optional-exposure composition; the five screens already use it. Use `formatPortMapping` consistently for read-only display.

Do **not** apply host availability checks indiscriminately: a container port, remote HAProxy backend port, or DinD range endpoint has different semantics. `pkg/web/Velez-UI/src/dialogs/CreateHaproxyInstanceDialog/PostgresScreen/PgBackendEditor/PgBackendEditor.tsx:125` has a plain remote-port input; `WebServerScreen` already uses `PortInput` for HTTP/HTTPS. Runner has no independent mapping editor in the inspected screen; its nested DinD form uses `DindPortRangesEditor`. DinD ranges need a range mode or shared validation primitives, not forced conversion to individual host-port availability checks.

## 3. Chures and local atoms

Installed `@vervstack/chures` is **0.0.42**. Its `pkg/web/Velez-UI/node_modules/@vervstack/chures/dist/index.d.ts:1` include `Button`, `Input`, `Checkbox`, `Dropdown`, `Toggle`, `Loader`, `SegmentedControl`, `ConfirmDialog`, `InfoDialog`, `ModalActions` and `SideDrawer`.

Key compatibility points:

- `Button` accepts native button props and variants including `primary`, `secondary`, `danger`, `ghost`, `unstyled`; local `warn`, `sm`, `fullWidth`, tooltip and `ariaLabel` need mapping/CSS.
- `Input` uses `value`/`setValue`, supports `label`, `error`, `inputClassName`, icons and native input attributes. Local `inputValue`/`onChange`, `onLeave`, hint and floating-label behavior need an adapter.
- Checkbox and Toggle use `checked`/`onChange`; Dropdown uses `options`, `value: string[]`, `onChange`, search/create and portal; SegmentedControl uses `options`, `value`, `onChange`. ConfirmDialog takes title, message, confirm/close callbacks and optional danger/labels.

**Import-site counts**, production source files, exact direct import matching, excluding tests: local Button **147**, direct chures Button **22**; local Input **49**, Choice **12**, Badge **8**, Search **0**, ActionButton **1**, IconButton **3**. Counts are files, not rendered instances, and omit indirect/barrel imports.

- `pkg/web/Velez-UI/src/components/base/Button.tsx:25`, `pkg/web/Velez-UI/src/components/base/Input.tsx:35`, `pkg/web/Velez-UI/src/components/base/Choice.tsx:17` and `pkg/web/Velez-UI/src/components/base/IconButton.tsx:12` render native controls themselves. `pkg/web/Velez-UI/src/components/base/ActionButton.tsx:9` renders a clickable `div`, with keyboard/semantic implications.
- `Badge` is a styled span, and `Search` composes local Input: retain them as compositions where useful, but make Input a chures adapter.
- Direct raw-control search in `src/dialogs` and `src/widgets` found **18 `<button>` occurrences in 10 files**, **zero literal `<select>`**, and **zero literal `type="checkbox"`** matches. Worst offenders: `widgets/deployments/DeploymentFilters.tsx` (5), `widgets/settings/ApiSettings/ApiSettings.tsx` (3), `widgets/service/DeploymentHistory/DeployRow.tsx` (2). The remaining eight occur in Sidebar, Vervonomicon, DeploymentWidget, DeployWidget, StepsDialog header/stepper and TrackOption. These are literal source counts, not a rendered DOM audit.

**Migration:** first convert local Button and Input to thin chures adapters preserving their public props and CSS; then Choice/IconButton/ActionButton, with keyboard and focus checks; finally replace direct raw controls where semantics match. Keep CSS adaptation centralized and verify disabled, error, tooltip, focus and form-submit behavior.

## 4. Lists, tables and dialog layout

`docs/product-rules/ui-pages.md:7` requires `SimpleTable` for applicable service tables, top-right `+`, `ThreeDotMenu` and `ConfirmDialog` for row deletion; instance names link to service pages and lists exclude ports and credentials.

- `pkg/web/Velez-UI/src/pages/dinds/components/DindRow/DindRow.tsx:18` links its name to the service page.
- `pkg/web/Velez-UI/src/pages/container-registry/components/RegistryInstanceRow/RegistryInstanceRow.tsx:50` links the name, but still exposes environment, port, Credentials expansion, image browser and a visible Drop action. This is outside the named list-file fixes.
- `pkg/web/Velez-UI/src/pages/webservers/WebServersPage.tsx:18` still declares Environment, HTTP and HTTPS columns.
- `pkg/web/Velez-UI/src/pages/couchdb/CouchdbPage.tsx:61` links names but displays environment, port, admin user and a Manage button; it is in the concurrent work area.
- `pkg/web/Velez-UI/src/pages/networks/NetworksPage.tsx:26` is a network-management list with create, attach and detach paths; foreign networks are the documented service-page exception. `pkg/web/Velez-UI/src/pages/networks/components/NetworkMemberRow/NetworkMemberRow.tsx:25` has a visible Detach action to check against the table rule.
- `pkg/web/Velez-UI/src/pages/services/parts/ContainerCard/ContainerCard.tsx:25` is a container/onboarding card rather than an instance-list row; it carries candidate environment into onboarding. I did not establish equivalent behavior for every runner and network row from source in this pass.

**Spacing:** I cannot substantiate ten gapless button groups from this source pass. Several likely candidates already have explicit gaps: PG connection actions `0.5rem`, CouchDB replication actions `0.5rem`, DinD range controls `0.5rem`, and cron actions `0.375rem`. A concrete cramped control is `pkg/web/Velez-UI/src/widgets/deployments/DeploymentFilters.module.css:136`, with `gap: 0.0625rem`; inspect its segmented controls visually before changing it. The requested top-ten visual ranking remains unverified.

Reusable shells include `pkg/web/Velez-UI/src/components/DialogShell/DialogShell.tsx` and `pkg/web/Velez-UI/src/dialogs/StepsDialog/StepsDialog.tsx:150`; chures `ConfirmDialog` is already used by `RemoveWebServerDialog` and onboarding confirmation components. Hand-built confirmation shells remain in `PgInstanceDropDialog`, `RegistryInstanceDropDialog`, `RunnerDropDialog` and `EnvironmentDeleteDialog`; consolidate applicable surviving flows, preserving pending/error behavior.
tokens used
65,118
## Audit scope

This is a read-only snapshot of the files inspected on disk. The listed concurrent edits may change individual findings and line numbers. No repository files or Git state were changed. I did not run the UI, so spacing and interaction observations below are based on source and CSS, not visual verification.

The governing rule is explicit: one Velez installation is one environment; UI requests should omit `environment`, while proto fields and environment RPCs remain for compatibility. See `docs/product-rules/ui-pages.md:18`.

## 1. Environment removal

Paths below are relative to `/Users/alexbukov/verv/Velez/pkg/web/Velez-UI/`.

### Store and request consumers

Remove or adapt the store in `pkg/web/Velez-UI/src/app/hooks/environment/Environment.ts:7`, including its `PROD` default. Direct production consumers are:

- `src/processes/api/{service,velez,verv_api}.ts` — notably `velez.ts` repeatedly injects the selected environment into requests.
- `src/model/smerds/Smerds.ts`
- `src/pages/networks/NetworksPage.tsx`
- `src/pages/services/parts/FinishOnboardingButton/FinishOnboardingButton.tsx`
- `src/pages/service/{DindServicePage,WebServerServicePage}.tsx`
- `src/pages/service/widgets/WebServerConfigs.tsx`
- `src/widgets/service/{ResourcesSection/ResourcesSection,Vervonomicon/Vervonomicon,CronsSection/CronsSection}.tsx`
- `src/dialogs/{CreateNetworkDialog/CreateNetworkDialog,AttachContainerDialog/AttachContainerDialog,ServiceProxyDialog/ServiceProxyDialog}.tsx`
- `src/dialogs/CreateServiceDialog/components/{NetworkGroupList/NetworkGroupList,AdoptForm/AdoptForm}.tsx`

Also update associated tests: `src/app/hooks/environment/Environment.test.ts`, `src/pages/networks/NetworksPage.test.tsx`, `src/dialogs/CreateNetworkDialog/CreateNetworkDialog.test.tsx`, and the `ResourcesSection` and `Vervonomicon` tests.

**Couplings that need more than removing a field:**

- `pkg/web/Velez-UI/src/processes/queries/crons.ts:9` disables queries when environment is empty; `pkg/web/Velez-UI/src/widgets/service/CronsSection/CronsSection.tsx:34` disables Add. Update query keys and invalidation together, including `pkg/web/Velez-UI/src/dialogs/AcmeCertsDialog/AcmeCertsDialog.tsx:33`.
- `pkg/web/Velez-UI/src/pages/service/WebServerServicePage.tsx:28` disables Certs, and `pkg/web/Velez-UI/src/pages/service/widgets/WebServerConfigs.tsx:186` disables Proxy, when environment is empty.
- Check `src/processes/queries/{services,networks,dinds}.ts` and `src/processes/api/networks.ts`: environment is part of request arguments, cache keys or invalidation. Follow the prop chain through `src/pages/service/widgets/Dind{CertificateSection,ExposureSection,ContainersTab}.tsx`, `src/dialogs/IssueDindCertificateDialog/IssueDindCertificateDialog.tsx`, `src/processes/dindBundleDownload.ts`, `src/dialogs/WebServerProxyDialog/{WebServerProxyDialog,useProxySubmit}.tsx`, and `src/processes/webServerProxy.ts`.
- VCN/onboarding groups preserve a candidate or group environment: `src/widgets/AvailableOnboardings/AvailableOnboardings.tsx`, `src/pages/services/parts/ContainerCard/ContainerCard.tsx`, `src/pages/webservers/WebServersPage.tsx`, `src/dialogs/CreateServiceDialog/openOnboardDialog.tsx`, `components/{NetworkGroupList/NetworkGroupList,AdoptForm/AdoptForm}.tsx`, and `processes/{onboardContext,webServerOnboardContext,buildPreviewRequest,buildRegisterContainerRequest}.ts`. Preserve group and network selection while removing environment propagation.
- `pkg/web/Velez-UI/src/pages/haproxy/components/HaproxyInstanceDetail/PostgresDetail.tsx:20` has a separate `PROD` fallback and filters PG backends by environment. HAProxy creation also copies environment in `src/dialogs/CreateHaproxyInstanceDialog/{PostgresScreen/PgBackendEditor/PgBackendEditor,CouchdbScreen/CouchdbEditor/CouchdbEditor}.tsx`; the CouchDB editor displays it in option labels.

### Pickers and free-text fields

**Environment `Dropdown`, backed by `ListEnvironmentsQuery`:**

- `src/dialogs/CreateServiceDialog/screens/CouchdbScreen/CouchdbScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/PostgresScreen/PostgresScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/RegistryScreen/RegistryScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/S3Screen/components/CreateS3InstanceForm/CreateS3InstanceForm.tsx`
- `src/dialogs/CreateServiceDialog/screens/WebServerScreen/WebServerScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/WebServerOnboardSteps/WebServerDetailsStep.tsx` — also displays the selected candidate’s environment.

**Free-text environment `Input`:**

- `src/dialogs/CreateServiceDialog/screens/RunnerScreen/RunnerScreen.tsx`
- `src/dialogs/CreateServiceDialog/screens/DindScreen/components/CreateDindDialogForm/CreateDindDialogForm.tsx`
- `src/widgets/CreateDindForm/CreateDindForm.tsx`
- `src/pages/dms/components/CreateDmsDialog/CreateDmsDialog.tsx`

Update the matching builders under `src/dialogs/CreateServiceDialog/screens/{CouchdbScreen,PostgresScreen,RegistryScreen,RunnerScreen,S3Screen}/processes/`, `src/widgets/CreateDindForm/processes/buildCreateDindRequest.ts`, and the onboarding context/builders listed above. Update the screen tests that mock `ListEnvironmentsQuery`. **Environment variables are a different feature**; do not remove the variable editors in Deploy or Cron.

### Settings, labels and columns

- Remove settings integration in `src/pages/settings/SettingsPage.tsx`, `src/widgets/settings/EnvironmentsSettings/` and `src/dialogs/Environment{Create,Manage,Delete}Dialog/`, including their tests. Remove unused UI query/mutation hooks from `pkg/web/Velez-UI/src/processes/queries/control_plane.ts:31`; retain backend RPC/proto compatibility.
- Environment list columns remain in `src/pages/{postgres/PostgresPage.tsx,postgres/components/PgInstanceRow/PgInstanceRow.tsx,haproxy/HaproxyPage.tsx,haproxy/components/HaproxyInstanceRow/HaproxyInstanceRow.tsx,container-registry/components/RegistryInstanceRow/RegistryInstanceRow.tsx,s3/components/S3InstanceRow/S3InstanceRow.tsx,webservers/WebServersPage.tsx,webservers/components/WebServerInstanceRow/WebServerInstanceRow.tsx,couchdb/CouchdbPage.tsx,dms/DmsPage.tsx}`. Check corresponding page column definitions and skeletons when changing rows.
- Other visible labels: `src/pages/dms/DmsServicePage.tsx`, `src/widgets/AvailableOnboardings/AvailableOnboardings.tsx`, `src/widgets/service/Vervonomicon/Vervonomicon.tsx`, and the WebServer onboarding step. The latter Vervonomicon field should be checked semantically before removal: it comes from documentation metadata.
- `src/pages/networks/NetworksPage.tsx:116` says “in this environment”; change the empty-state wording as part of removal.

Several PG, S3, CouchDB, HAProxy and VCN files above overlap the stated concurrent work; re-read them before editing.

## 2. Ports

| Component | Role and API | Direct production callers |
|---|---|---|
| `pkg/web/Velez-UI/src/widgets/PortExposure/PortExposure.tsx:8` | One optional published host port; `isExposed`, string `value`, disabled, exposure/value/validity callbacks. Uses `PortInput`. | CreateService `PostgresScreen`, `CouchdbScreen`, `RegistryScreen`, `S3Screen/components/CreateS3InstanceForm`; `CreateHaproxyInstanceDialog/InstanceScreen`. |
| `pkg/web/Velez-UI/src/widgets/PortsWidget.tsx:9` | Editable list of service→host mappings; `ports`, optional `onChange`, `isRunning`, invalidity callback. Uses `PortMapping`. | `src/widgets/deploy/DeployWidget.tsx`. It currently mutates the incoming `ports` array and entries. |
| `pkg/web/Velez-UI/src/components/smerd/PortMapping.tsx:10` | One editable service/host pair, optional running link and host validity/error. | `PortsWidget` only. |
| `pkg/web/Velez-UI/src/dialogs/CreateServiceDialog/components/PortMappingTable/PortMappingTable.tsx:11` | Adoption editor: existing container port and host, export checkbox, new host; `rows`, `hasVolumes`, `isInvalid`, row and per-port validity callbacks. | `CreateServiceDialog/components/AdoptForm/AdoptForm.tsx`. |
| `pkg/web/Velez-UI/src/components/base/PortInput.tsx:10` | Single **host** port, nullable numeric value; checks configured pool and availability, supports current occupied port. | `PortExposure`, `PortMapping`, `PortMappingTable`, `WebServerScreen`, `PluginManageDialog/plugins/screens/StatefullPgSettingsScreen`. |
| `pkg/web/Velez-UI/src/widgets/DindPortRangesEditor/DindPortRangesEditor.tsx:8` | DinD 1:1 ports/ranges; `rows`, `onChange`, `disabled`. | `CreateDindDialogForm`, `DindExposureSection`. |
| `pkg/web/Velez-UI/src/processes/mappings/ports.ts:1` | Read-only `formatPortMapping(containerPort, hostPort)`. | `PgInstanceRow`, `CouchdbPage`, `PgConnectionSection`, `CouchdbConnectionSection`. |

**Recommendation:** make one shared mapping editor from `PortsWidget` and `PortMappingTable`, with modes for editable mappings and adoption’s existing-host/export columns; migrate `DeployWidget` and `AdoptForm`. Keep `PortInput` as the host-port atom and `PortExposure` as its optional-exposure composition; the five screens already use it. Use `formatPortMapping` consistently for read-only display.

Do **not** apply host availability checks indiscriminately: a container port, remote HAProxy backend port, or DinD range endpoint has different semantics. `pkg/web/Velez-UI/src/dialogs/CreateHaproxyInstanceDialog/PostgresScreen/PgBackendEditor/PgBackendEditor.tsx:125` has a plain remote-port input; `WebServerScreen` already uses `PortInput` for HTTP/HTTPS. Runner has no independent mapping editor in the inspected screen; its nested DinD form uses `DindPortRangesEditor`. DinD ranges need a range mode or shared validation primitives, not forced conversion to individual host-port availability checks.

## 3. Chures and local atoms

Installed `@vervstack/chures` is **0.0.42**. Its `pkg/web/Velez-UI/node_modules/@vervstack/chures/dist/index.d.ts:1` include `Button`, `Input`, `Checkbox`, `Dropdown`, `Toggle`, `Loader`, `SegmentedControl`, `ConfirmDialog`, `InfoDialog`, `ModalActions` and `SideDrawer`.

Key compatibility points:

- `Button` accepts native button props and variants including `primary`, `secondary`, `danger`, `ghost`, `unstyled`; local `warn`, `sm`, `fullWidth`, tooltip and `ariaLabel` need mapping/CSS.
- `Input` uses `value`/`setValue`, supports `label`, `error`, `inputClassName`, icons and native input attributes. Local `inputValue`/`onChange`, `onLeave`, hint and floating-label behavior need an adapter.
- Checkbox and Toggle use `checked`/`onChange`; Dropdown uses `options`, `value: string[]`, `onChange`, search/create and portal; SegmentedControl uses `options`, `value`, `onChange`. ConfirmDialog takes title, message, confirm/close callbacks and optional danger/labels.

**Import-site counts**, production source files, exact direct import matching, excluding tests: local Button **147**, direct chures Button **22**; local Input **49**, Choice **12**, Badge **8**, Search **0**, ActionButton **1**, IconButton **3**. Counts are files, not rendered instances, and omit indirect/barrel imports.

- `pkg/web/Velez-UI/src/components/base/Button.tsx:25`, `pkg/web/Velez-UI/src/components/base/Input.tsx:35`, `pkg/web/Velez-UI/src/components/base/Choice.tsx:17` and `pkg/web/Velez-UI/src/components/base/IconButton.tsx:12` render native controls themselves. `pkg/web/Velez-UI/src/components/base/ActionButton.tsx:9` renders a clickable `div`, with keyboard/semantic implications.
- `Badge` is a styled span, and `Search` composes local Input: retain them as compositions where useful, but make Input a chures adapter.
- Direct raw-control search in `src/dialogs` and `src/widgets` found **18 `<button>` occurrences in 10 files**, **zero literal `<select>`**, and **zero literal `type="checkbox"`** matches. Worst offenders: `widgets/deployments/DeploymentFilters.tsx` (5), `widgets/settings/ApiSettings/ApiSettings.tsx` (3), `widgets/service/DeploymentHistory/DeployRow.tsx` (2). The remaining eight occur in Sidebar, Vervonomicon, DeploymentWidget, DeployWidget, StepsDialog header/stepper and TrackOption. These are literal source counts, not a rendered DOM audit.

**Migration:** first convert local Button and Input to thin chures adapters preserving their public props and CSS; then Choice/IconButton/ActionButton, with keyboard and focus checks; finally replace direct raw controls where semantics match. Keep CSS adaptation centralized and verify disabled, error, tooltip, focus and form-submit behavior.

## 4. Lists, tables and dialog layout

`docs/product-rules/ui-pages.md:7` requires `SimpleTable` for applicable service tables, top-right `+`, `ThreeDotMenu` and `ConfirmDialog` for row deletion; instance names link to service pages and lists exclude ports and credentials.

- `pkg/web/Velez-UI/src/pages/dinds/components/DindRow/DindRow.tsx:18` links its name to the service page.
- `pkg/web/Velez-UI/src/pages/container-registry/components/RegistryInstanceRow/RegistryInstanceRow.tsx:50` links the name, but still exposes environment, port, Credentials expansion, image browser and a visible Drop action. This is outside the named list-file fixes.
- `pkg/web/Velez-UI/src/pages/webservers/WebServersPage.tsx:18` still declares Environment, HTTP and HTTPS columns.
- `pkg/web/Velez-UI/src/pages/couchdb/CouchdbPage.tsx:61` links names but displays environment, port, admin user and a Manage button; it is in the concurrent work area.
- `pkg/web/Velez-UI/src/pages/networks/NetworksPage.tsx:26` is a network-management list with create, attach and detach paths; foreign networks are the documented service-page exception. `pkg/web/Velez-UI/src/pages/networks/components/NetworkMemberRow/NetworkMemberRow.tsx:25` has a visible Detach action to check against the table rule.
- `pkg/web/Velez-UI/src/pages/services/parts/ContainerCard/ContainerCard.tsx:25` is a container/onboarding card rather than an instance-list row; it carries candidate environment into onboarding. I did not establish equivalent behavior for every runner and network row from source in this pass.

**Spacing:** I cannot substantiate ten gapless button groups from this source pass. Several likely candidates already have explicit gaps: PG connection actions `0.5rem`, CouchDB replication actions `0.5rem`, DinD range controls `0.5rem`, and cron actions `0.375rem`. A concrete cramped control is `pkg/web/Velez-UI/src/widgets/deployments/DeploymentFilters.module.css:136`, with `gap: 0.0625rem`; inspect its segmented controls visually before changing it. The requested top-ten visual ranking remains unverified.

Reusable shells include `pkg/web/Velez-UI/src/components/DialogShell/DialogShell.tsx` and `pkg/web/Velez-UI/src/dialogs/StepsDialog/StepsDialog.tsx:150`; chures `ConfirmDialog` is already used by `RemoveWebServerDialog` and onboarding confirmation components. Hand-built confirmation shells remain in `PgInstanceDropDialog`, `RegistryInstanceDropDialog`, `RunnerDropDialog` and `EnvironmentDeleteDialog`; consolidate applicable surviving flows, preserving pending/error behavior.
