import { OverviewPage } from '../src/app/pages/overview';
import { rev1215WorkspaceTab } from './rev1215-workspace-tab';
import { ConsoleWorkspaceContext } from '../src/features/terminal/console-context';
// Isolated synthetic fixture: imports the product views, never the frozen renderer.
import { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import App from '../src/app/App';
import { prepareMenuLayout } from './menu-layout-fixture';
import { prepareEventLayout } from './event-layout-fixture';
import { prepareWorkspaceLoad } from './workspace-load-fixture';
import { AccessScreen } from '../src/features/access/access-screen';
import type { Page } from '../src/app/desktop';
import { Desktop } from '../src/app/desktop';
import {
  NavigationControlsContext,
  type EventsSubPage,
  type SessionDetailTab,
} from '../src/app/navigation-controls';
import {
  NetworkPulse,
  emptyNetworkPulse,
} from '../src/features/equipment/network-pulse-context';
import { Equipment } from '../src/app/pages/equipment';
import { EventsPage } from '../src/app/pages/events-page';
import {
  WorkspaceContext,
  type WorkspaceActions,
} from '../src/shared/workspace-context';
import { Chart } from '../src/shared/ui/Chart';
import type { DataState } from '../src/shared/ui/DataBlock';
import { DataBlock } from '../src/shared/ui/DataBlock';
import '../src/shared/ui/kit.css';
import '../src/shared/ui/tokens.css';
import { credentialSceneReady, installFixture } from './layout-fixture';
import { WorkspaceScene } from './workspace-scenes';
import { CollectorLayoutScene } from './collector-layout-fixture';
import { AIDiagLayoutScene } from './ai-diag-layout-fixture';
import { Cfg129LayoutScene } from './network-service-fixture';
const query = new URLSearchParams(location.search);
const requestedScene = query.get('scene') || 'login';
const rev1215Scene = /^r121[56]-/.test(requestedScene);
const signalDeviceScene = ['r1212-02', 'r1212-03'].includes(requestedScene);
const scene =
  rev1215Scene ||
  requestedScene.startsWith('r1212-') ||
  query.get('fixtureScene')?.startsWith('r1213-')
    ? query.get('fixtureScene') || requestedScene
    : requestedScene;
installFixture();
const workspaceLoad =
  scene.startsWith('carga-') || scene === 'ws-load-benchmark';
const menuLayout = scene.startsWith('r1210-') || scene === 'ws-group-benchmark';
const fixtureTheme = query.get('theme') || 'light';
if (workspaceLoad) prepareWorkspaceLoad(scene, fixtureTheme);
if (menuLayout) prepareMenuLayout(scene, fixtureTheme);
const eventLayout = scene.startsWith('r1213-');
if (eventLayout) prepareEventLayout(scene, fixtureTheme);
const noop = () => {};
const signalConsole = { pick: noop, terminal: noop, ping: noop };
const diagWorkspace: WorkspaceActions = {
  isSecondaryWindow: false,
  openInNewTab: noop,
  openInNewWindow: noop,
  openRoute: noop,
  openDeviceContextMenu: noop,
  openSessionContextMenu: noop,
  openAI: noop,
  trashedCount: 0,
  setTrashedCount: noop,
};
export function Vitrine() {
  const states: [string, DataState][] = [
    ['Sem leitura', { state: 'unread', action: noop }],
    ['Carregando', { state: 'loading' }],
    [
      'Atualizando',
      {
        state: 'refreshing',
        content: (
          <dl className="kv">
            <dt>CPU</dt>
            <dd>8%</dd>
            <dt>Memória</dt>
            <dd>41%</dd>
          </dl>
        ),
      },
    ],
    [
      'Pronto',
      {
        state: 'ready',
        content: (
          <dl className="kv">
            <dt>CPU</dt>
            <dd>8%</dd>
            <dt>Temperatura</dt>
            <dd>Não informado nesta leitura</dd>
          </dl>
        ),
      },
    ],
    ['Vazio', { state: 'empty', message: 'Nenhum reinício encontrado' }],
    [
      'Falhou',
      {
        state: 'failed',
        reason: 'Credencial recusada pelo equipamento',
        technical: 'SSH_TIMEOUT · tentativa há 2 min',
        retry: noop,
      },
    ],
    ['Sem suporte', { state: 'not-supported', resource: 'temperatura' }],
    ['Não feito', { state: 'unbuilt', slice: 'L-ROT' }],
  ];
  const epoch = 1793800000,
    wave = (i: number, base: number, amp: number) =>
      +(
        base +
        amp *
          (0.55 * Math.sin(i / 2.3) +
            0.3 * Math.sin(i / 1.1 + 1) +
            0.15 * Math.sin(i * 1.7))
      ).toFixed(2);
  const x = Array.from({ length: 30 }, (_, i) => epoch + i * 2),
    values = (base: number, amp: number, shift: number) =>
      x.map((_, i) =>
        i === 16 || i === 17 ? null : wave(i + shift, base, amp),
      );
  const sessions = [
    72,
    74,
    73,
    76,
    79,
    81,
    84,
    83,
    86,
    88,
    null,
    null,
    89,
    91,
    90,
    70,
    78,
    85,
    90,
    92,
    94,
    95,
    97,
    99,
  ];
  const format = (v: number | null) =>
    v == null
      ? '—'
      : v >= 1000
        ? `${(v / 1000).toLocaleString('pt-BR', { maximumFractionDigits: 2 })} Gbps`
        : v >= 1
          ? `${v.toLocaleString('pt-BR', { maximumFractionDigits: 1 })} Mbps`
          : v === 0
            ? '0'
            : `${Math.round(v * 1000)} Kbps`;
  return (
    <>
      <h1>Vitrine — bloco de dado (8 estados)</h1>
      <div className="grid">
        {states.map(([label, data]) => (
          <div key={label}>
            <div className="state">Estado: {label}</div>
            <DataBlock
              title="Título do bloco"
              source="SSH"
              age="há 12 s"
              data={data}
            />
          </div>
        ))}
      </div>
      <h2>Gráfico</h2>
      <div className="pair">
        <DataBlock
          title="Tráfego"
          source="SSH"
          age="há 2 s"
          data={{
            state: 'ready',
            content: (
              <Chart
                label="Tráfego"
                x={x}
                series={[
                  {
                    label: 'Download',
                    token: '--chart-down',
                    values: values(11, 6, 0),
                  },
                  {
                    label: 'Upload',
                    token: '--chart-up',
                    values: values(1.1, 0.45, 4),
                  },
                ]}
                format={format}
                formatX={(t) => new Date(t * 1000).toISOString().slice(11, 19)}
                xSteps={[2, 5, 10, 20, 30, 60, 120, 300]}
                live={false}
              />
            ),
          }}
        />
        <DataBlock
          title="Curva de sessões"
          source="local"
          age="há 6 min"
          data={{
            state: 'ready',
            content: (
              <Chart
                label="Curva de sessões"
                x={sessions.map((_, i) => epoch - 86400 + i * 3600)}
                series={[
                  {
                    label: 'Sessões online',
                    token: '--chart-down',
                    values: sessions,
                  },
                ]}
                format={(v) => (v == null ? '—' : String(Math.round(v)))}
                formatX={(t) => new Date(t * 1000).toISOString().slice(11, 16)}
                xSteps={[3600, 10800, 21600, 43200, 86400]}
                markers={[15]}
              />
            ),
          }}
        />
      </div>
    </>
  );
}
function sceneEquipmentId(scene: string) {
  const base = scene.startsWith('ficha-') ? scene.slice(6) : '';
  if (
    base.startsWith('ccr-centro') ||
    scene === 'curva-sessoes' ||
    scene.startsWith('sessao-')
  )
    return 'CCR-CENTRO';
  if (base.startsWith('ap-norte') || scene === 'ap-modo-estacao')
    return 'AP-NORTE';
  if (base.startsWith('ap-sul')) return 'AP-SUL';
  if (base.startsWith('cpe-0001')) return 'CPE-0001';
  if (base.startsWith('ptp-0001')) return 'PTP-0001';
  return base.startsWith('eqp-0001') ? 'EQP-0001' : '';
}

function renderSpecialScene(scene: string, theme: string, ready: boolean) {
  const attr = ready || undefined;
  if (scene.startsWith('ws-')) {
    return (
      <div data-layout-ready={attr}>
        <WorkspaceScene scene={scene} theme={theme} />
      </div>
    );
  }
  if (scene.startsWith('cfg129-') || scene.startsWith('r1214-')) {
    return (
      <div data-layout-ready={attr}>
        <Cfg129LayoutScene scene={scene} theme={theme} />
      </div>
    );
  }
  if (scene.startsWith('ia-')) {
    return (
      <div data-layout-ready={attr}>
        <AIDiagLayoutScene scene={scene} theme={theme} />
      </div>
    );
  }
  if (scene.startsWith('collector-')) {
    return (
      <div data-layout-ready={attr}>
        <CollectorLayoutScene
          scene={scene}
          theme={theme}
          inventory={
            <Equipment profile="visual" activation="fixture" connected />
          }
        />
      </div>
    );
  }
  return null;
}

function Scene() {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    void credentialSceneReady().then(() =>
      requestAnimationFrame(() => requestAnimationFrame(() => setReady(true))),
    );
  }, []);
  const [theme, setTheme] = useState(query.get('theme') || 'light');
  const mode =
    scene === 'criar'
      ? 'register'
      : scene === 'recuperar'
        ? 'recover'
        : scene === 'redefinir'
          ? 'reset'
          : 'login';
  const [page, setPage] = useState<Page>(
    scene === 'grupos'
      ? 'grupos'
      : scene === 'vitrine'
        ? 'vitrine'
        : scene === 'empresas'
          ? 'companies'
          : scene === 'config'
            ? 'settings'
            : scene === 'visao'
              ? 'overview'
              : scene === 'credenciais' || scene.startsWith('credencial-')
                ? 'credentials'
                : scene.startsWith('ppp-') ||
                    scene === 'ficha-ap-norte-cliente-rev11' ||
                    scene === 'sessao-enlace-rev11'
                  ? 'pppoe'
                  : 'equipment',
  );
  const [sheetTab, setSheetTab] = useState('');
  const [sheetSubTab, setSheetSubTab] = useState('');
  const [eventsSub, setEventsSub] = useState<EventsSubPage>('general');
  const [sessionTab, setSessionTab] = useState<SessionDetailTab>('information');
  useEffect(() => {
    if (scene !== 'ppp-historico-rev9a') return;
    const eventos =
      document.querySelector<HTMLAnchorElement>('a[href="#eventos"]');
    eventos?.click();
    requestAnimationFrame(() => {
      document
        .querySelector<HTMLAnchorElement>('a[href="#eventos/quedas"]')
        ?.click();
    });
  }, []);
  const equipmentId = sceneEquipmentId(scene);
  const special = renderSpecialScene(scene, theme, ready);
  if (special) return special;
  return (
    <div data-layout-ready={ready || undefined}>
      {['login', 'criar', 'recuperar', 'redefinir', 'codigo'].includes(
        scene,
      ) ? (
        <AccessScreen
          theme={theme}
          setTheme={setTheme}
          setup={scene !== 'login'}
          connected
          busy={false}
          error=""
          recovery={scene === 'codigo' ? 'XXXX-XXXX-XXXX' : ''}
          initialMode={mode}
          acknowledge={noop}
          submit={noop}
        />
      ) : (
        <NavigationControlsContext.Provider
          value={{
            back: noop,
            forward: noop,
            canBack: signalDeviceScene,
            canForward: signalDeviceScene,
            sheetTab,
            sheetSubTab,
            setSheetTab,
            setSheetSubTab,
            eventsSub,
            setEventsSub,
            pppScreen: 'sessions',
            setPPPScreen: noop,
            sessionTab,
            setSessionTab,
          }}
        >
          <WorkspaceContext.Provider
            value={
              rev1215Scene || scene.startsWith('m1211-diag-')
                ? diagWorkspace
                : undefined
            }
          >
            <Desktop
              page={page}
              tabBar={rev1215WorkspaceTab(
                requestedScene,
                String(page),
                equipmentId,
              )}
              overview={
                <OverviewPage profile="visual" activation="fixture" connected />
              }
              navigate={setPage}
              brand={{ name: 'Empresa-0001', accent: 'teal', logo: '' }}
              account="Administrador"
              theme={theme}
              setTheme={setTheme}
              connected
              busy={false}
              companies={[
                { id: 'visual', name: 'Empresa-0001', count: 5 },
                { id: 'other', name: 'Empresa-0002', count: 0 },
              ]}
              activeProfile="visual"
              create={noop}
              enter={noop}
              logout={noop}
              unavailable={noop}
              security={noop}
              changePassword={async () => true}
              events={
                <EventsPage
                  profile="visual"
                  activation="fixture"
                  connected
                  sub={eventsSub}
                  openEquipment={noop}
                />
              }
              inventory={
                scene === 'vitrine' ? (
                  <Vitrine />
                ) : (
                  <Equipment
                    profile="visual"
                    activation="fixture"
                    connected
                    credentialsPage={page === 'credentials'}
                    groupsPage={page === 'grupos'}
                    pppPage={page === 'pppoe'}
                    addPage={page === 'adicionar'}
                    onAdd={() => setPage('adicionar')}
                    onAddBack={() => setPage('equipment')}
                    targetID={equipmentId}
                  />
                )
              }
            />
          </WorkspaceContext.Provider>
        </NavigationControlsContext.Provider>
      )}
    </div>
  );
}
// The reference shows a network that has just answered.
const networkPulse = {
  pulse: 'ok',
  reading: { ...emptyNetworkPulse, network: 'ok' },
  lastGoodAt: performance.now(),
  publish: () => {},
  register: () => () => {},
};
createRoot(document.getElementById('root')!).render(
  workspaceLoad || menuLayout || eventLayout ? (
    <div data-layout-ready>
      <App />
    </div>
  ) : (
    <ConsoleWorkspaceContext.Provider
      value={signalDeviceScene || rev1215Scene ? signalConsole : undefined}
    >
      <NetworkPulse.Provider value={networkPulse}>
        <Scene />
      </NetworkPulse.Provider>
    </ConsoleWorkspaceContext.Provider>
  ),
);
