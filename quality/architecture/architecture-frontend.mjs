import ts from "../../frontend/node_modules/typescript/lib/typescript.js";
import fs from "node:fs";
import path from "node:path";
const sourceRoot = path.resolve("frontend/src");
// Only files directly inside platform/wails/ may import the generated Wails bindings.
const wailsAdapter = path.join(sourceRoot, "platform/wails");
const terminalEmulator = path.join(sourceRoot, "features/terminal/console-emulator.ts");
const terminalBridge = path.join(wailsAdapter, "console.ts");
const equipmentBridge = path.join(wailsAdapter, "equipment.ts");
const collectorBridge = path.join(wailsAdapter, "collector.ts");
const aiDiagBridge = path.join(wailsAdapter, "aidiag.ts");
const monitoringBridge = path.join(wailsAdapter, "monitoring.ts");
const entrypoint = path.join(sourceRoot, "main.tsx");
const errorBoundary = path.join(sourceRoot, "shared/ui/ErrorBoundary.tsx");
const errorBridge = path.join(wailsAdapter, "ui-error.ts");
const bridgeRoots = new Set([
  "window",
  "globalThis",
  "self",
  "parent",
  "top",
  "frames",
  "go",
  "runtime",
]);
const genericAPIs = new Set([
  "eval",
  "Function",
  "fetch",
  "WebSocket",
  "XMLHttpRequest",
  "require",
]);
const externalModules = new Set([
  "react",
  "react-dom/client",
  "react-dom",
  "vitest",
  "@testing-library/react",
  "@testing-library/jest-dom/vitest",
]);

const layers = new Map([
  ["access", 0],
  ["equipment", 1],
  ["inventory", 2],
  ["terminal", 2],
  ["monitoring", 2],
  ["pppoe", 3],
  ["radio", 4],
  ["concentrator", 4],
]);

function checkLayers(filename, target, problems) {
  // Test journeys may compose all capabilities; shared remains a leaf for all files.
  if (/\.test\.[^/]+$/.test(filename)) return;
  const from = path.relative(sourceRoot, filename).split(path.sep);
  const to = path.relative(sourceRoot, target).split(path.sep);
  if (to[0] === "app" && from[0] !== "app" && filename !== entrypoint)
    problems.push("app dependency outside app or main");
  if (from[0] !== "features" || to[0] !== "features" || from[1] === to[1])
    return;
  const sourceLayer = layers.get(from[1]);
  const targetLayer = layers.get(to[1]);
  if (sourceLayer === undefined || targetLayer === undefined) {
    problems.push("unknown feature layer");
    return;
  }
  if (targetLayer < sourceLayer) return;
  const edge = `frontend/src/${from.join("/")} -> frontend/src/${to.join("/")}`;
  problems.push("feature layer dependency: " + edge);
}

function insideSource(file) {
  return file.startsWith(sourceRoot + path.sep);
}
function regularFile(file) {
  try {
    return fs.lstatSync(file).isFile() && insideSource(fs.realpathSync(file));
  } catch {
    return false;
  }
}
function approvedErrorBoundary(filename, source) {
  if (filename !== errorBoundary) return undefined;
  const classes = source.statements.filter(ts.isClassDeclaration);
  const match = classes.find((node) => node.name?.text === "ErrorBoundary");
  if (!match || classes.filter((node) => node.name?.text === "ErrorBoundary").length !== 1)
    return undefined;
  const base = match.heritageClauses?.find(
    (clause) => clause.token === ts.SyntaxKind.ExtendsKeyword,
  )?.types[0]?.expression;
  if (!base || !ts.isIdentifier(base) || base.text !== "Component")
    return undefined;
  const importsComponent = source.statements.some((node) => {
    if (!ts.isImportDeclaration(node) || node.moduleSpecifier.text !== "react")
      return false;
    const bindings = node.importClause?.namedBindings;
    return bindings && ts.isNamedImports(bindings) && bindings.elements.some(
      (item) => !item.propertyName && item.name.text === "Component",
    );
  });
  const hasErrorHook = match.members.some(
    (member) => ts.isMethodDeclaration(member) && ts.isIdentifier(member.name) &&
      ["getDerivedStateFromError", "componentDidCatch"].includes(member.name.text),
  );
  return importsComponent && hasErrorHook ? match : undefined;
}

function insideErrorBoundary(node, boundary) {
  if (!boundary) return false;
  for (let parent = node.parent; parent; parent = parent.parent) {
    if (ts.isClassLike(parent)) return parent === boundary;
  }
  return false;
}

function isWindowErrorListener(filename, node) {
  if (filename !== entrypoint || node.text !== "window") return false;
  const access = node.parent;
  const call = access?.parent;
  if (!ts.isPropertyAccessExpression(access) || access.expression !== node ||
      access.questionDotToken || access.name.text !== "addEventListener" ||
      !ts.isCallExpression(call) || call.expression !== access ||
      call.questionDotToken || call.arguments.length !== 2) return false;
  const [event, listener] = call.arguments;
  return ts.isStringLiteral(event) &&
    ["error", "unhandledrejection"].includes(event.text) &&
    (ts.isArrowFunction(listener) || ts.isFunctionExpression(listener));
}

function inspect(name, code) {
  const filename = path.resolve(name);
  const source = ts.createSourceFile(
    name,
    code,
    ts.ScriptTarget.Latest,
    true,
    name.endsWith("tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
  );
  const boundary = approvedErrorBoundary(filename, source);
  const isTest = /\.test\.[^/]+$/.test(filename);
  const isTestSupport = filename.startsWith(
    path.join(sourceRoot, "shared/testing") + path.sep,
  );
  const forbiddenName =
    /\b(L0[0-9][A-Z0-9]*|BF0[0-9]|T[0-9]+|focal|piloto|live2|cpu90|avulso)\b/i;
  const problems = source.parseDiagnostics.map(() => "unparseable source");
  if (isTest && forbiddenName.test(path.basename(filename)))
    problems.push("test filename must name behavior");
  function check(spec, sideEffect = false) {
    if (!isTest && !isTestSupport && spec.includes("shared/testing/"))
      problems.push("production imports test support");
    if (spec.includes("wailsjs")) {
      if (
        path.dirname(filename) !== wailsAdapter ||
        ![
          "../../../wailsjs/infradesktop/internal/adapters/presentation/app",
          "../../../wailsjs/infradesktop/internal/adapters/presentation/models",
          "../../../wailsjs/infradesktop/internal/modules/equipment/models",
        ].includes(spec)
      ) {
        problems.push("binding outside canonical presentation adapter");
      }
      return;
    }
    if (!spec.startsWith(".")) {
      const chartImport =
        filename === path.join(sourceRoot, "shared/ui/Chart.tsx") &&
        (spec === "uplot" ||
          (sideEffect && spec === "uplot/dist/uPlot.min.css"));
      const terminalImport = filename === terminalEmulator &&
        (spec === "@xterm/xterm" || spec === "@xterm/addon-fit" ||
          (sideEffect && spec === "@xterm/xterm/css/xterm.css"));
      if (!chartImport && !terminalImport && !externalModules.has(spec))
        problems.push("external capability: " + spec);
      return;
    }
    const resolved = path.resolve(path.dirname(filename), spec);
    const testingRoot = path.join(sourceRoot, "shared/testing");
    if (
      !isTest &&
      !isTestSupport &&
      (resolved === testingRoot || resolved.startsWith(testingRoot + path.sep))
    )
      problems.push("production imports test support");
    if (!insideSource(resolved) || /[?#\0]/.test(spec)) {
      problems.push(
        "local import outside inspected source tree or unsupported loader",
      );
      return;
    }
    const sharedRoot = path.join(sourceRoot, "shared") + path.sep;
    if (
      filename.startsWith(sharedRoot) &&
      !filename.startsWith(path.join(sharedRoot, "testing") + path.sep) &&
      !resolved.startsWith(sharedRoot)
    )
      problems.push("shared dependency outside shared");
    const ext = path.extname(resolved);
    if (ext === ".css") {
      if (!sideEffect || !regularFile(resolved))
        problems.push("CSS must be a regular local side-effect asset");
      else checkLayers(filename, resolved, problems);
      return;
    }
    if (ext && ext !== ".ts" && ext !== ".tsx") {
      problems.push("uninspected local module format: " + spec);
      return;
    }
    const candidates = ext
      ? [resolved]
      : [
          resolved + ".ts",
          resolved + ".tsx",
          path.join(resolved, "index.ts"),
          path.join(resolved, "index.tsx"),
        ];
    const target = candidates.find(regularFile);
    if (!target) problems.push("local module missing or unsafe: " + spec);
    else checkLayers(filename, target, problems);
  }
  function visit(n) {
    if (ts.isCallExpression(n)) {
      const callee = n.expression.getText(source);
      if (
        isTest &&
        /^(it|test|describe)(\.(only|skip|each))?(\([\s\S]*\))?$/.test(
          callee,
        ) &&
        n.arguments[0] &&
        ts.isStringLiteralLike(n.arguments[0]) &&
        forbiddenName.test(n.arguments[0].text)
      )
        problems.push("test title must name behavior");
      if (
        callee === "vi.mock" &&
        n.arguments[0] &&
        ts.isStringLiteral(n.arguments[0]) &&
        /platform\/wails\/presentation$/.test(n.arguments[0].text)
      ) {
        const factory = n.arguments[1];
        let sharedFactory = false;
        let factoryCall = false;
        function scan(node) {
          if (
            ts.isCallExpression(node) &&
            node.expression.kind === ts.SyntaxKind.ImportKeyword &&
            node.arguments[0] &&
            ts.isStringLiteral(node.arguments[0]) &&
            /shared\/testing\/presentation-mock$/.test(node.arguments[0].text)
          )
            sharedFactory = true;
          if (
            ts.isCallExpression(node) &&
            ts.isPropertyAccessExpression(node.expression) &&
            node.expression.name.text === "presentationMock"
          )
            factoryCall = true;
          ts.forEachChild(node, scan);
        }
        if (factory) scan(factory);
        if (!sharedFactory || !factoryCall)
          problems.push("presentation mock must use shared factory");
      }
    }
    if (
      ts.isImportTypeNode(n) &&
      ts.isLiteralTypeNode(n.argument) &&
      ts.isStringLiteral(n.argument.literal)
    ) {
      const spec = n.argument.literal.text;
      if (spec.includes("wailsjs"))
        problems.push(
          "dynamic Wails binding import bypasses nominal allowlist",
        );
      else check(spec);
    }
    if (ts.isImportDeclaration(n) || ts.isExportDeclaration(n)) {
      if (
        n.moduleSpecifier &&
        n.moduleSpecifier.text ===
          "../../../wailsjs/infradesktop/internal/adapters/presentation/app"
      ) {
        const approved = new Set([
          "ListDeviceLog",
          "ReadDeviceLog",
          "ExportDeviceLog",
          "ListEvents",
          "ListConfig", "SaveConfig", "CompareConfig", "DownloadConfig",
          "RegistrationStatus",
          "ConfirmRegistration",
          "EquipmentGroups",
          "CreateEquipmentGroup",
          "RenameEquipmentGroup",
          "DeleteEquipmentGroup",
          "InventoryImportStatus",
          "CancelInventoryImport",
          "SaveDiscardedImport",
          "ChooseInventoryImport",
          "ReviewInventoryImport",
          "ConfirmInventoryImport",
          "SaveInventoryTemplate",
          "GetRadioIndexPage",
          "SetCredentialDefault",
          "GetRadio",
          "GetAPStationSignals",
          "StartRadio",
          "RadioStatus",
          "CancelRadio",
          "CancelRadioOperation",
          "ConfirmRadioFamily",
          "GetRadioLink",
          "ConfirmRadioLink",
          "DropRadioLink",
          "SwitchRadioLogin",
          "GetInterfaceAPs",
          "SetInterfaceAPs",
          "GetEnlace",
          "ConfirmEnlaceAP",
          "StartPPPoECollection",
          "StartPPPoECatalog",
          "StartPPPoERadius",
          "StartPPPoEPing",
          "StartAPPingWindow",
          "PPPoEDiagnosticStatus",
          "CancelPPPoEDiagnostic",
          "GetPPPoEDiagnostic",
          "ListPPPoEDiagnostic",
          "PPPoECollectionStatus",
          "CancelPPPoECollection",
          "GetPPPoECurrent",
          "GetPPPoEObservation",
          "ListPPPoESessions",
          "ListPPP",
          "ExportPPP",
          "GetPPPSummary",
          "GetPPPoESession",
          "SavePPPoEReference",
          "ListPPPoEReferences",
          "DeletePPPoEReference",
          "ComparePPPoE",
          "ExportPPPoE",
          "StartPPPoERead",
          "GetDeviceMonitoring",
          "StopPPPoETraffic",
          "PPPoEReadStatus",
          "CancelPPPoERead",
          "CancelPPPoEReadOperation",
          "PPPoEReadPage",
          "PPPoEContextCounts",
          "PPPoESessionHistory",
          "ExportSessionHistory",
          "ExportPPPoEOperational",
          "Status",
          "Register",
          "Login",
          "Recover",
          "ResetAccount",
          "ChangePassword",
          "Logout",
          "CreateCompany",
          "SelectCompany",
          "SetTheme",
          "RenewRecovery",
          "CopyRecovery",
          "AckRecovery",
          "SaveRecovery",
          "GetBrand",
          "SaveBrand",
          "CancelQuery",
          "ConfirmTrust",
          "ResetTrust",
          "GetEquipment",
          "EnrollmentStatus",
          "InspectTrust",
          "ListCredentials",
          "ListEquipment",
          "ListEquipmentFiltered",
          "ListTrashedEquipment",
          "EquipmentCounters",
          "BulkUpdateEquipment",
          "RestoreEquipment",
          "SetEquipmentNote",
          "StartEquipmentMaintenance",
          "EndEquipmentMaintenance",
          "TrashEquipment",
          "CloseSecondaryWindows",
          "CopyText",
          "OpenExternalURL",
          "OpenWindow",
          "SetWindowTitle",
          "SetInventoryColumns",
          "ExportInventory",
          "GetTablePreference",
          "SetTablePreference",
          "PutCredential",
          "DeleteCredential",
          "QueryStatus",
          "SaveEquipment",
          "SetEquipmentActive",
          "StartQuery",
          "ReportUIError",
        ]);
        if (filename === terminalBridge) {
          for (const binding of ["TerminalOpen", "TerminalPing", "TerminalNext", "TerminalSend", "TerminalClose",
            "OpenConsoleWindow", "ConsoleWindowData", "WaitConsoleWindow", "WaitPingMeasurement", "CloseConsoleWindow"])
            approved.add(binding);
        }
        if (filename === equipmentBridge) {
          for (const binding of ["ListEquipmentPulsePolicies", "SetEquipmentPulsePolicy", "RemoveEquipmentPulsePolicy"])
            approved.add(binding);
        }
        if (filename === collectorBridge) {
          for (const binding of ["CollectorContact", "CollectorStatus", "CollectorHealth", "CollectorTest", "CollectorConfigure", "CollectorMigrate",
            "CollectorUsers", "CollectorInvite", "CollectorSaveInvite", "CollectorClearInvite", "CollectorChangeUser", "CollectorRevokeMachine", "CollectorJoin",
            "CollectorFinishPassword", "CollectorPreviewInvite", "CollectorReadInvite",
            "CollectorServerIdentity", "CollectorBeginInstall", "CollectorInstallProgress",
            "CollectorAcknowledgeInstall", "CollectorUseExisting", "CollectorCreateLocal", "CollectorLoginCompany",
            "NetworkServiceStatus", "NetworkServiceLink", "NetworkServiceUnlink"])
            approved.add(binding);
        }
        if (filename === aiDiagBridge) {
          for (const binding of ["AIStatus", "AIAskStart", "AIAskStatus", "AIAskCancel", "AIHistory",
            "CopyAIAnswer", "SaveAIAnswer",
            "AIBindingTestStart", "AIBindingTestStatus", "AIBindingSave", "AIBindingRemove", "AIBindingPreferences"])
            approved.add(binding);
        }
        if (filename === monitoringBridge) {
          for (const binding of ["MonitoringSeries", "MonitoringInterfaces", "MonitoringAvailability",
            "MonitoringAPCapacity", "MonitoringLogAnalysis"])
            approved.add(binding);
        }
        const clause = n.importClause;
        if (
          !ts.isImportDeclaration(n) ||
          !clause ||
          clause.name ||
          !clause.namedBindings ||
          !ts.isNamedImports(clause.namedBindings) ||
          clause.namedBindings.elements.some(
            (e) => !approved.has((e.propertyName || e.name).text),
          )
        )
          problems.push("unapproved Wails binding");
      }
      if (n.moduleSpecifier)
        check(
          n.moduleSpecifier.text,
          ts.isImportDeclaration(n) && !n.importClause,
        );
    }
    if (ts.isImportEqualsDeclaration(n))
      problems.push("unsupported import assignment");
    if (
      ts.isCallExpression(n) &&
      n.expression.kind === ts.SyntaxKind.ImportKeyword
    ) {
      if (n.arguments.length !== 1 || !ts.isStringLiteral(n.arguments[0]))
        problems.push("dynamic unbounded import");
      else if (n.arguments[0].text.includes("wailsjs"))
        problems.push(
          "dynamic Wails binding import bypasses nominal allowlist",
        );
      else check(n.arguments[0].text);
    }
    if (ts.isMetaProperty(n) ||
        (n.kind === ts.SyntaxKind.ThisKeyword && !insideErrorBoundary(n, boundary)))
      problems.push("uninspected global or module loader access");
    if (ts.isIdentifier(n)) {
      // A member/type/object key names data, not a global variable reference.
      // Keep expression roots, shorthand and destructuring bindings fail-closed;
      // window.parent still visits/rejects the window expression independently.
      const memberName =
        (ts.isPropertyAccessExpression(n.parent) && n.parent.name === n) ||
        (ts.isPropertySignature(n.parent) && n.parent.name === n) ||
        (ts.isPropertyAssignment(n.parent) && n.parent.name === n);
      // This is an architectural subset, not a sandbox for arbitrary hostile JS.
      if (bridgeRoots.has(n.text) && !memberName && !isWindowErrorListener(filename, n))
        problems.push("direct or aliased runtime root");
      if (genericAPIs.has(n.text))
        problems.push("generic execution/network API");
      if (n.text === "document") {
        const access = n.parent;
        const call = access?.parent;
        const mounting =
          filename === entrypoint &&
          ts.isPropertyAccessExpression(access) &&
          access.expression === n &&
          access.name.text === "getElementById" &&
          ts.isCallExpression(call) &&
          call.expression === access;
        if (!mounting) problems.push("DOM global outside narrow root mount");
      }
    }
    ts.forEachChild(n, visit);
  }
  visit(source);
  return problems;
}
const boundaryFixture = `import { Component } from "react";
class ErrorBoundary extends Component {
  componentDidCatch(error) { this.props.report(error); }
}`;
const errorListenerFixture = "window.addEventListener('error', (event) => report(event))";
const errorBindingFixture = "import {ReportUIError} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app'";
const contactBindingFixture = "import {CollectorContact} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app'";
for (const [name, code, bad] of [
  ["x.ts", "import fs from 'node:fs'", true],
  ["helper.ts", "import {exec} from 'node:child_process'", true],
  [
    "view.ts",
    "import {Status} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app'",
    true,
  ],
  ["view.ts", "window.go.presentation.App.Status()", true],
  ["view.ts", "import(target)", true],
  ["x.ts", "import React from 'react'", false],
  [errorBoundary, boundaryFixture, false],
  [path.join(sourceRoot, "shared/ui/AnotherBoundary.tsx"), boundaryFixture, true],
  [errorBoundary, boundaryFixture.replace("class ErrorBoundary", "class OtherBoundary"), true],
  [errorBoundary, boundaryFixture.replace("extends Component", "extends Base"), true],
  [errorBoundary, boundaryFixture.replace("componentDidCatch", "render"), true],
  [errorBoundary, boundaryFixture + "class Other extends Component { render() { return this.props; } }", true],
  [entrypoint, errorListenerFixture, false],
  [entrypoint, errorListenerFixture.replace("'error'", "'unhandledrejection'"), false],
  [entrypoint, errorListenerFixture.replace("'error'", "'click'"), true],
  [entrypoint, errorListenerFixture.replace("(event) => report(event)", "listener"), true],
  [entrypoint, "window.onerror = (event) => report(event)", true],
  [path.join(sourceRoot, "another.tsx"), errorListenerFixture, true],
  [errorBridge, errorBindingFixture, false],
  [errorBridge, errorBindingFixture.replace("ReportUIError", "ReportOtherError"), true],
  [path.join(sourceRoot, "app/ui-error.ts"), errorBindingFixture, true],
  [collectorBridge, contactBindingFixture, false],
  [path.join(wailsAdapter, "other.ts"), contactBindingFixture, true],
  [errorBoundary, "import.meta.env.MODE", true],
]) {
  const got = inspect(name, code);
  if (Boolean(got.length) !== bad)
    throw Error("frontend guard fixture failed: " + code);
  console.log("frontend fixture:", name, "rejected=", Boolean(got.length));
}
const files = [];
let bad = false;
function collect(dir) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isSymbolicLink()) {
      console.error(p, ["source symlink is outside the inspected subset"]);
      bad = true;
    } else if (e.isDirectory()) collect(p);
    else if (e.isFile() && /\.tsx?$/.test(p)) files.push(p);
    else if (!e.isFile() || path.extname(p) !== ".css") {
      console.error(p, [
        "unsupported source format; allow only inspected TS/TSX and CSS assets",
      ]);
      bad = true;
    }
  }
}
if (fs.lstatSync(sourceRoot).isSymbolicLink()) {
  console.error("source root must not be a symlink");
  process.exit(1);
}
collect(sourceRoot);
// Every authored TS/TSX helper is inspected, including unreachable files and tests.
for (const f of files) {
  const issues = inspect(f, fs.readFileSync(f, "utf8"));
  if (issues.length) {
    console.error(f, issues);
    bad = true;
  }
}
if (bad) process.exit(1);
console.log(
  "ARQ-001 frontend source/helper imports and binding boundary: PASS",
);
