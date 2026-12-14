import type { LogRow } from '../src/platform/wails/device-log';
import type { EventRow, EventSeverity } from '../src/platform/wails/events';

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
  ].map(([stamp, message]) =>
    logRow(
      'CCR-CENTRO',
      stamp,
      'ppp',
      `<${login}>: ${message}`,
      message.includes('failed') ? 'error' : 'info',
    ),
  );
}

function sessionEvents(login: string): EventRow[] {
  const timeline: [string, EventSeverity, string, string, number][] = [
    [
      '2026-11-18T16:50:00',
      'medium',
      'PPP_DROP',
      'Sem resposta do roteador do cliente',
      89,
    ],
    [
      '2026-11-18T16:49:00',
      'medium',
      'PPP_AUTH_FAILURE',
      '1 recusa · entrou 3 min depois',
      180,
    ],
    [
      '2026-11-18T16:40:00',
      'critical',
      'AP_DROP',
      'AP-NORTE · 14 de 18 clientes saíram em 2 min',
      720,
    ],
    ['2026-11-17T22:13:00', 'low', 'PPP_DROP', 'Pedido do cliente', 85],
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
) {
  if (scene && /^r1215-(18|19|20|21|22)-/.test(scene)) {
    return {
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
        query: { subject?: string },
      ) => {
        const rows = query.subject ? sessionEvents(query.subject) : [];
        return result({
          rows,
          total: rows.length,
          at: date('2026-11-18T16:52:14'),
        });
      },
    };
  }
  switch (scene) {
    case 'r1215-09-acoes-do-bloco':
      return { ListConfig: async () => result(configFixture(time)) };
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
