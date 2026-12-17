import type { LogRow } from '../src/platform/wails/device-log';
import type {
  PPRow,
  PPSessionHistory,
} from '../src/platform/wails/pppoe-types';
import type { EventRow, EventSeverity } from '../src/platform/wails/events';
import { rev1215ConcentratorCatalog } from './rev1215-concentrator';

export function accessListFixture() {
  return [
    {
      mac: '02:00:5E:00:00:01',
      authentication: 'yes',
      forwarding: 'yes',
      comment: 'cliente-0001',
    },
    {
      mac: '02:00:5E:00:00:04',
      authentication: 'yes',
      forwarding: 'yes',
      comment: 'cliente-0004',
    },
    {
      mac: '',
      authentication: 'no',
      forwarding: '',
      comment: 'bloqueia o resto',
    },
  ].map(({ mac, authentication, forwarding, comment }) => ({
    kind: 'access-list',
    concentrator: {
      fields: {
        'mac-address': mac,
        interface: 'wlan1',
        'signal-range': '-80..120',
        authentication,
        forwarding,
        comment,
      },
    },
  }));
}

const date = (stamp: string) => new Date(`${stamp}-03:00`).toISOString();

export function fixtureClock(scene: string, fallbackScene: string) {
  if (scene === 'r1215-06-saude-da-coleta') return date('2026-11-30T13:12:00');
  if (scene.startsWith('r1216-') || /^r1215-(18|19|21|22)-/.test(scene))
    return date('2026-11-18T16:53:10');
  if (/^r1215-20-/.test(scene)) return date('2026-11-12T17:26:00');
  return fallbackScene === 'sessao-trafego-ao-vivo'
    ? '2026-11-04T16:47:40Z'
    : '2026-11-04T12:00:00Z';
}

export function fixtureReadEndAt(scope: string, now: number, fallback: string) {
  const delay = { traffic: 0, 'ap-access-list': 48_000 }[scope];
  return delay === undefined ? fallback : new Date(now - delay).toISOString();
}

export function fixtureSession<T extends PPRow>(row: T, scene: string): T {
  if (
    row.login !== 'cliente-0001' ||
    (!scene.startsWith('r1216-') && !/^r1215-(17|18|19|20|21|22)-/.test(scene))
  )
    return row;
  return {
    ...row,
    address: '198.51.100.10',
    encoding: 'RADIUS',
    blocked:
      scene.startsWith('r1216-04-') ||
      scene.startsWith('r1215-18-') ||
      scene.startsWith('r1216-08-') ||
      row.blocked,
    context: {
      ...row.context,
      ...(scene.startsWith('r1216-04-') && {
        download_limit: '30000',
        upload_limit: '11000',
      }),
      association: 'associated',
      service: 'service14',
      vlan: 1005,
      interface: '<pppoe-cliente-0001>',
      delegated_prefix: '2001:db8:100::/56',
      secret_state: 'disabled',
    },
  };
}

export function fixtureEquipmentRows(
  scene: string,
  deviceId: string | undefined,
  scope: string,
  rows: object[],
) {
  if (scope !== 'equipment' || !/^r1215-(08|09|13|17)-/.test(scene))
    return rows;
  const counters = {
    'CCR-CENTRO': { used: 0, size: 2 },
    'AP-NORTE': { used: 0, size: 1 },
    'CPE-0001': { used: 1, size: 2 },
  };
  const counter = counters[deviceId as keyof typeof counters];
  if (!counter) return rows;
  return rows.map((row) =>
    'kind' in row && row.kind === 'restarts' ? { ...row, ...counter } : row,
  );
}

function logRow(
  device: string,
  stamp: string,
  category: string,
  message: string,
  severity = 'info',
): LogRow {
  const at = date(stamp);
  return {
    device,
    device_id: device,
    at,
    last_at: at,
    category,
    severity,
    message,
    repeat: 1,
    event: '',
  };
}

function wirelessLogFixture() {
  const stations = [
    ['2026-12-13T14:02:31', '16', 'extensive data loss', -71, 240],
    ['2026-12-13T13:40:05', '07', 'queda do AP (14 clientes juntos)', -63, 720],
    ['2026-12-13T11:18:44', '30', 'sem resposta da estação', -74, 0],
    ['2026-12-13T09:55:12', '17', 'desligou do lado do cliente', -59, 38],
    ['2026-12-12T22:10:03', '16', 'extensive data loss', -72, 120],
  ] as const;
  return stations.flatMap(([stamp, suffix, reason, signal, seconds]) => {
    const station = `02:00:5E:00:00:${suffix}@wlan1`;
    const departed = logRow(
      'AP-NORTE',
      stamp,
      'wireless',
      `${station}: disconnected, ${reason}, signal strength ${signal}`,
    );
    if (!seconds) return [departed];
    const at = new Date(Date.parse(departed.at) + seconds * 1000).toISOString();
    return [
      { ...departed, at, last_at: at, message: `${station}: connected` },
      departed,
    ];
  });
}

function sessionLogFixture(login: string) {
  return [
    ['2026-11-18T16:52:10', 'authenticated'],
    ['2026-11-18T16:52:10', 'connected'],
    ['2026-11-18T16:50:41', 'terminating... - peer is not responding'],
    ['2026-11-18T16:50:41', 'disconnected'],
    ['2026-11-18T16:49:02', `user ${login} authentication failed`],
    ['2026-11-17T22:14:55', 'authenticated'],
    ['2026-11-17T22:13:30', 'terminating... - user request'],
  ].map(([stamp, message]) => {
    const row = logRow(
      'CCR-CENTRO',
      stamp,
      'ppp',
      `<${login}>: ${message}`,
      message.includes('failed') ? 'error' : 'info',
    );
    return { ...row, topics: `pppoe,ppp,${row.severity}` };
  });
}

const equipmentLogRecords = [
  [
    '19T14:02:11',
    'ppp',
    'info',
    '<pppoe-cliente-0007>: terminating... - peer is not responding',
    'PPP_SESSION',
    1,
  ],
  [
    '19T14:02:30',
    'access',
    'info',
    'user infranet logged in from 192.0.2.5 via ssh',
    '',
    1204,
  ],
  [
    '19T14:02:29',
    'access',
    'info',
    'user infranet logged out from 192.0.2.5 via ssh',
    '',
    1198,
  ],
  [
    '19T14:01:50',
    'access',
    'error',
    'login failure for user erp from 192.0.2.250 via api',
    'LOGIN_FAILURE',
    546,
  ],
  [
    '19T13:59:02',
    'interface',
    'warning',
    'ether1 excessive or late collision, link duplex mismatch?',
    'PORT_COLLISION',
    730,
  ],
  [
    '19T13:40:12',
    'wireless',
    'info',
    '02:00:5E:00:00:21@wlan1: disconnected, extensive data loss, signal strength -78',
    'WIRELESS_DROP',
    1,
  ],
  [
    '19T12:20:03',
    'access',
    'info',
    'user admin logged in from 192.0.2.10 via winbox',
    'DEVICE_ACCESS',
    1,
  ],
  [
    '19T12:00:36',
    'config',
    'info',
    'ppp secret <cliente-0081> removed by script:erp_login_local',
    'CONFIG_CHANGE',
    54,
  ],
  [
    '19T12:00:36',
    'script',
    'error',
    'script error: failure: secret with the same name already exists',
    'SCRIPT_ERROR',
    1,
  ],
  [
    '19T10:59:36',
    'ppp',
    'info',
    'VPN-ERP: terminating... - peer is not responding',
    'VPN_DOWN',
    17,
  ],
  [
    '19T08:12:40',
    'dhcp',
    'error',
    'pool6 refused acquire: bad preferred prefix! (1)',
    'DHCP',
    5,
  ],
  [
    '19T06:01:02',
    'routing',
    'warning',
    'ospf-instance-1 { version: 2 router-id: 192.0.2.1 } neighbor state change',
    '',
    93,
  ],
  [
    '18T03:12:09',
    'system',
    'error',
    'router was rebooted without proper shutdown, probably power outage',
    'POWER_REBOOT',
    1,
  ],
] as const;

function equipmentLogFixture(): LogRow[] {
  return equipmentLogRecords.map(
    ([stamp, category, severity, message, event, repeat]) => ({
      ...logRow('CCR-CENTRO', `2026-11-${stamp}`, category, message, severity),
      event,
      repeat,
      own: message.startsWith('user infranet '),
    }),
  );
}

function sessionHistoryFixture(row: PPRow): PPSessionHistory[] {
  const rows = [
    ['18T16:52:10', '', 'Sessão atual'],
    ['12T08:14:00', '18T16:50:41', 'Sem resposta do roteador do cliente'],
    ['11T19:02:00', '12T08:13:00', 'Perda de enlace'],
    ['11T17:30:00', '11T19:00:00', 'Lacuna de coleta'],
    ['09T07:35:00', '11T17:25:00', 'Pedido do cliente'],
    ['07T07:04:00', '09T07:34:00', 'Perda de enlace'],
    ['04T06:37:00', '04T07:03:00', 'Perda de enlace'],
    ['03T07:44:00', '04T06:36:00', 'Não informado'],
    ['02T21:09:00', '03T06:14:00', 'Perda de enlace'],
    ['02T10:30:00', '02T21:08:00', 'Perda de enlace'],
    ['01T08:15:00', '02T10:29:00', 'Perda de enlace'],
    ['01T07:00:00', '01T08:14:00', 'Pedido do cliente'],
  ];
  return rows.map(([start, stop, reason], i) => ({
    id: i + 1,
    kind: reason === 'Lacuna de coleta' ? 'gap' : 'session',
    device_id: 'CCR-CENTRO',
    login: row.login,
    connected_at: date(`2026-11-${start}`),
    disconnected_at: stop ? date(`2026-11-${stop}`) : '',
    reason,
    outage_seconds: i === 3 ? 5400 : undefined,
    row,
  }));
}

function sessionEvents(login: string): EventRow[] {
  const timeline: [string, EventSeverity, string, string, number][] = [
    [
      '2026-11-18T16:50:00',
      'medium',
      'PPP_SESSION',
      'Sem resposta do roteador do cliente',
      89,
    ],
    [
      '2026-11-18T16:49:00',
      'medium',
      'PPP_AUTH_REFUSED',
      '1 recusa · entrou 3 min depois',
      180,
    ],
    [
      '2026-11-18T16:40:00',
      'critical',
      'AP_CLIENTS_LOST',
      'AP-NORTE · 14 de 18 clientes saíram em 2 min · esta queda faz parte',
      720,
    ],
    ['2026-11-17T22:13:00', 'low', 'PPP_SESSION', 'Pedido do cliente', 85],
  ];
  return timeline.map(([stamp, severity, kind, reason_text, seconds], i) => {
    const started_at = date(stamp);
    return {
      kind,
      severity,
      reason_text,
      subject: login,
      subject_kind: 'login',
      state: 'closed',
      event_id: 'session-event-' + i,
      device_id: 'CCR-CENTRO',
      device: 'CCR-CENTRO',
      started_at,
      ended_at: new Date(Date.parse(started_at) + seconds * 1000).toISOString(),
      before: '',
      after: '',
      reason: reason_text,
      source: 'SSH',
      count: 1,
    };
  });
}

function configFixture(time: number) {
  return {
    supported: true,
    busy: false,
    status: { code: 'OK' },
    versions: [
      {
        id: 'fixture',
        created_at: new Date(time - 3600_000).toISOString(),
        origin: 'automatic',
      },
    ],
  };
}

export function fixtureOperations(
  scene: string | null,
  time: number,
  result: (value: object) => unknown,
  session?: PPRow,
) {
  if (
    scene &&
    (scene.startsWith('r1216-') || /^r1215-(18|19|20|21|22)-/.test(scene))
  ) {
    return {
      ...(scene.startsWith('r1216-') &&
        session && {
          PPPoESessionHistory: async (
            _p: string,
            _a: string,
            _device: string,
            query: {
              login?: string;
              reason?: string;
              cursor?: string;
              days?: number;
            },
          ) => {
            return fixtureHistoryPage(session, time, query, result);
          },
        }),
      ListDeviceLog: async (
        _p: string,
        _a: string,
        query: { login?: string; limit?: number },
      ) => {
        const rows = sessionLogFixture(query.login || 'cliente-0001');
        return result({
          rows: rows.slice(0, query.limit),
          total: rows.length,
          at: date('2026-11-18T16:53:10'),
        });
      },
      ListEvents: async (
        _p: string,
        _a: string,
        query: { subject?: string; kind?: string },
      ) => {
        const rows = query.subject ? sessionEvents(query.subject) : [];
        if (query.kind === 'CPE_TRANSFERRED' && session)
          rows.push({
            ...sessionEvents(session.login)[0],
            kind: query.kind,
            severity: 'low',
            event_id: 'transfer-one',
            subject: 'CPE-0001',
            before: 'cliente-0031',
            after: session.login,
            started_at: date('2026-11-17T11:02:00'),
            ended_at: '',
            reason_text:
              'CPE-0001 era de cliente-0031, que saiu deste IP (198.51.100.10); o AP e o caller-id confirmaram este login',
          });
        return result({
          rows,
          total: rows.length,
          at: new Date(time - 4000).toISOString(),
        });
      },
    };
  }
  switch (scene) {
    case 'r1215-08-concentrador-resumo':
      return rev1215ConcentratorCatalog(result, session);
    case 'r1215-09-acoes-do-bloco':
      return {
        ...rev1215ConcentratorCatalog(result, session),
        ListConfig: async () => result(configFixture(time)),
      };
    case 'r1215-12-log-do-equipamento':
      return {
        ListDeviceLog: async () => {
          const rows = equipmentLogFixture();
          return result({
            rows,
            total: rows.length,
            at: date('2026-11-19T14:02:35'),
          });
        },
      };
    case 'r1215-14-ap-desconexoes':
      return {
        ListDeviceLog: async () =>
          result({
            rows: wirelessLogFixture(),
            total: 9,
            at: date('2026-12-13T14:07:31'),
          }),
      };
    default:
      return {};
  }
}

function fixtureHistoryPage(
  session: PPRow,
  time: number,
  query: { reason?: string; cursor?: string; days?: number },
  result: (value: object) => unknown,
) {
  const from = time - (query.days || 90) * 86_400_000;
  const rows = sessionHistoryFixture(session).filter(
    (row) =>
      (!query.reason || row.reason === query.reason) &&
      (!row.disconnected_at || Date.parse(row.disconnected_at) >= from),
  );
  const offset = query.cursor ? Number(query.cursor) : 0;
  return result({
    history: rows.slice(offset, offset + 7),
    total: rows.length,
    next_cursor: rows.length > offset + 7 ? String(offset + 7) : '',
  });
}
