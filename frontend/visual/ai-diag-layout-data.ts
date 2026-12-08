import type {
  AIAskJob,
  AIHistoryItem,
  AIProviderStatus,
} from '../src/platform/wails/aidiag';

export const FIXTURE_CLIS: AIProviderStatus[] = [
  {
    id: 'claude',
    name: 'Claude Code',
    status: 'Instalada e com login',
    available: true,
  },
  {
    id: 'codex',
    name: 'Codex',
    status: 'Instalada e com login',
    available: true,
  },
  {
    id: 'agy',
    name: 'Gemini (agy)',
    status: 'Não encontrada',
    available: false,
  },
];

export const FIXTURE_HISTORY: AIHistoryItem[] = [
  {
    id: '0',
    when: 'hoje 14:20',
    who: 'admin-01',
    ai: 'Claude',
    provider: 'claude',
    provider_label: 'Claude Code',
    model: 'sonnet',
    effort: 'medium',
    scope: 'AP-NORTE',
    question: 'O que aconteceu com AP-NORTE nas últimas 24 h?',
    answer:
      'O que aconteceu: AP-NORTE (192.0.2.10) perdeu 14 de 18 clientes às 13:40, ' +
      'no mesmo minuto em que ENERGIA-NORTE (192.0.2.30) parou de responder.\n\n' +
      'Provável causa: falta de energia na Torre Norte, não defeito do AP.\n\n' +
      'O que fazer: confirmar a alimentação da Torre Norte e acompanhar o cabo do AP.',
    steps: [
      'resumo_equipamentos Toda a empresa · 0,3 s',
      'eventos AP-NORTE · 24 h · 0,5 s',
      'log_classificado AP-NORTE · 2 h · 0,4 s',
    ],
    what_read: 'eventos 24 h · log 2 h · leitura agora 1×',
    duration: '14 s',
    elapsed_sec: 14,
    status: 'OK',
    result: 'Respondida',
    occurred_at: '2026-12-01T14:20:00Z',
  },
  {
    id: '1',
    when: 'hoje 11:05',
    who: 'tecnico-02',
    ai: 'Codex',
    scope: 'cliente-0007',
    question: 'Por que o cliente-0007 caiu hoje de manhã?',
    what_read: 'quedas PPP 7 dias · sessão · sinal da CPE',
    duration: '22 s',
    status: 'OK',
    result: 'Respondida',
    occurred_at: '2026-12-01T11:05:00Z',
  },
  {
    id: '2',
    when: 'hoje 10:40',
    who: 'admin-01',
    ai: 'Claude',
    scope: 'Toda a empresa',
    question: 'Quais equipamentos estão piorando esta semana?',
    what_read: '—',
    duration: '10 s',
    status: 'UNAVAILABLE',
    result: 'Falhou na preparação',
    occurred_at: '2026-11-30T18:40:00Z',
  },
];

const RESPONSE_JOB: AIAskJob = {
  id: 'ia-fixture-1',
  state: 'SUCCEEDED',
  provider: 'claude',
  provider_label: 'Claude Code',
  model: 'sonnet',
  effort: 'medium',
  timeout_sec: 120,
  scope: 'Toda a empresa',
  question: 'O que aconteceu com AP-NORTE nas últimas 24 h?',
  answer:
    'Resumo: AP-NORTE perdeu 14 de 18 clientes às 13:40, no mesmo minuto em que CPE-0001 e ENERGIA-NORTE pararam de responder. ' +
    'A causa mais provável é falta de energia na Torre Norte, não defeito do AP.\n\n' +
    'Antes disso: a leitura do AP vinha falhando por tempo esgotado desde 13:52 (19 vezes em 12 h), com o ping normal; ' +
    'vale conferir o cabo ou a carga do AP.',
  cited_events: [
    { label: '19/11 13:40 · AP perdeu clientes' },
    { label: '19/11 14:05 · Queda massiva (incidente #12)' },
    { label: '19/11 13:52 · Leitura falhando' },
  ],
  what_read:
    'resumo da empresa · eventos de AP-NORTE (24 h) · log de AP-NORTE (2 h)',
  elapsed_sec: 14,
  completed_at: 'hoje 14:20',
};

export const RUNNING_JOB: AIAskJob = {
  ...RESPONSE_JOB,
  state: 'RUNNING',
  elapsed_sec: 6,
  thought:
    'Vou começar pelo resumo para ver quem está fora agora.\n' +
    'equip-0012 tem 14 clientes a menos que ontem. Vou olhar os eventos dele nas últimas 24 h.',
  steps: [
    { phase: 'prepare', done: true, elapsed_ms: 400 },
    { phase: 'connect', done: true, target: '7 ferramentas', elapsed_ms: 1200 },
    {
      phase: 'tool',
      tool: 'resumo_equipamentos',
      target: 'toda a empresa',
      done: true,
      elapsed_ms: 300,
    },
    {
      phase: 'tool',
      tool: 'eventos',
      target: 'equip-0012',
      window: 'últimas 24 h',
      done: false,
      elapsed_ms: 0,
    },
    { phase: 'tool', tool: 'log_classificado', done: false, elapsed_ms: 0 },
  ],
};

export const FIXTURE_JOB: AIAskJob = {
  ...RESPONSE_JOB,
  thought:
    RUNNING_JOB.thought +
    '\nÀs 13:40 caíram equip-0012, equip-0031 e equip-0044 no mesmo minuto; equip-0044 é a energia da torre. ' +
    'Isso aponta para falta de energia.' +
    '\nVou conferir o log para ver se o equip-0012 reiniciou por energia.',
  steps: [
    ...(RUNNING_JOB.steps || []).slice(0, 3),
    {
      phase: 'tool',
      tool: 'eventos',
      target: 'equip-0012',
      window: 'últimas 24 h',
      done: true,
      elapsed_ms: 500,
    },
    {
      phase: 'tool',
      tool: 'log_classificado',
      target: 'equip-0012',
      window: '2 h · só problemas',
      done: true,
      elapsed_ms: 400,
    },
    { phase: 'write', done: true, elapsed_ms: 0 },
  ],
};

export function aiDiagFixtureOperations(visualScene: string) {
  const unlinked = ['ia-config', 'ia-vazia', 'm1211-diag-sem-ia'].includes(
    visualScene,
  );
  const job = ['ia-andamento', 'm1211-diag-andamento'].includes(visualScene)
    ? RUNNING_JOB
    : FIXTURE_JOB;
  return {
    AIStatus: async () => ({
      code: 'OK',
      clis: FIXTURE_CLIS,
      mcp_ready: true,
      tools: [
        'resumo_equipamentos',
        'eventos',
        'log_classificado',
        'saude_recursos',
        'sessoes_pppoe',
        'presenca_ping',
        'ler_agora',
      ],
      settings: {
        default: unlinked ? '' : 'claude',
        timeout_sec: 120,
        providers: unlinked
          ? {}
          : {
              claude: {
                provider: 'claude',
                model: 'sonnet',
                effort: 'medium',
                tested_at: '2026-12-02T14:20:00Z',
                test_ms: 3100,
              },
            },
      },
    }),
    AIHistory: async () => ({ code: 'OK', items: FIXTURE_HISTORY }),
    AIAskStart: async () => ({ code: 'OK', job }),
    AIAskStatus: async () => ({ code: 'OK', job }),
    AIAskCancel: async () => ({
      code: 'OK',
      job: { ...job, state: 'CANCELLED' },
    }),
  };
}
