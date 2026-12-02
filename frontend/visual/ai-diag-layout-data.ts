import type {
  AIAskJob,
  AIHistoryItem,
  AIProviderStatus,
} from '../src/platform/wails/aidiag';

export const FIXTURE_CLIS: AIProviderStatus[] = [
  { id: 'claude', name: 'Claude', status: 'logado', available: true },
  { id: 'codex', name: 'Codex', status: 'logado', available: true },
  {
    id: 'agy',
    name: 'Gemini (agy)',
    status: 'não encontrado neste computador',
    available: false,
  },
];

export const NO_CLIS: AIProviderStatus[] = [
  {
    id: 'claude',
    name: 'Claude',
    status: 'não encontrado neste computador',
    available: false,
  },
  {
    id: 'codex',
    name: 'Codex',
    status: 'não encontrado neste computador',
    available: false,
  },
  {
    id: 'agy',
    name: 'Gemini (agy)',
    status: 'não encontrado neste computador',
    available: false,
  },
];

export const FIXTURE_HISTORY: AIHistoryItem[] = [
  {
    id: '0',
    when: 'hoje 14:20',
    who: 'admin-01',
    ai: 'Claude',
    scope: 'AP-NORTE',
    question: 'O que aconteceu com AP-NORTE nas últimas 24 h?',
    what_read: 'eventos 24 h · log 2 h · leitura agora 1×',
    duration: '14 s',
    status: 'OK',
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
    occurred_at: '2026-12-01T11:05:00Z',
  },
  {
    id: '2',
    when: 'ontem 18:40',
    who: 'admin-01',
    ai: 'Claude',
    scope: 'Toda a empresa',
    question: 'Quais equipamentos estão piorando esta semana?',
    what_read: 'saúde 7 dias · eventos 7 dias',
    duration: '31 s',
    status: 'OK',
    occurred_at: '2026-11-30T18:40:00Z',
  },
];

export const FIXTURE_JOB: AIAskJob = {
  id: 'ia-fixture-1',
  state: 'SUCCEEDED',
  provider: 'claude',
  provider_label: 'Claude',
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
    'eventos de AP-NORTE (24 h) · log de AP-NORTE (2 h) · leitura agora: clientes do AP (1×)',
  elapsed_sec: 14,
  completed_at: 'hoje 14:20',
};

export function aiDiagFixtureOperations(visualScene: string) {
  const noCLI = visualScene === 'ia-sem-cli';
  return {
    AIStatus: async () => ({
      code: 'OK',
      clis: noCLI ? NO_CLIS : FIXTURE_CLIS,
    }),
    AIHistory: async () => ({ code: 'OK', items: FIXTURE_HISTORY }),
    AIAskStart: async () => ({ code: 'OK', job: FIXTURE_JOB }),
    AIAskStatus: async () => ({ code: 'OK', job: FIXTURE_JOB }),
    AIAskCancel: async () => ({
      code: 'OK',
      job: { ...FIXTURE_JOB, state: 'CANCELLED' },
    }),
  };
}
