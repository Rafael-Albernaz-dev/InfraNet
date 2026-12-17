import type {
  NetworkServiceRecentCall,
  NetworkServiceStatus,
} from '../../platform/wails/collector';

export type NetworkServiceTone = 'muted' | 'on' | 'aviso' | 'off';

export type NetworkServiceStateKind =
  | 'unlinked'
  | 'pending'
  | 'sending'
  | 'outage'
  | 'rate_limit'
  | 'format_rejected'
  | 'revoked'
  | 'auth_error';

export type FormattedStatus = {
  tone: NetworkServiceTone;
  main: string;
  detail: string;
};

export type FormattedRecentCall = {
  time: string;
  what: string;
  items: string;
  resultTone: NetworkServiceTone;
  resultText: string;
  duration: string;
};

export const UNIFIED_INVITE_ERROR =
  'Token inválido, já usado, expirado ou revogado. Gere outro no Serviço de Rede.';

export function validateNetworkServiceEndpoint(raw: string): {
  valid: boolean;
  message?: string;
} {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { valid: false, message: 'Informe o endereço do Serviço de Rede.' };
  }
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return {
      valid: false,
      message: 'Endereço inválido. Use https:// seguido do endereço.',
    };
  }
  if (parsed.protocol === 'https:') {
    return { valid: true };
  }
  if (parsed.protocol === 'http:') {
    const host = parsed.hostname.toLowerCase();
    if (host === '127.0.0.1' || host === 'localhost' || host === '::1') {
      return { valid: true };
    }
    return {
      valid: false,
      message:
        'Fora deste computador, o endereço precisa começar com https://.',
    };
  }
  return {
    valid: false,
    message: 'Fora deste computador, o endereço precisa começar com https://.',
  };
}

export function mapNetworkServiceError(code: string): string {
  if (code === 'COLLECTOR_ACTIVE') {
    return (
      'Esta conta já tem um coletor ativo no Serviço de Rede. ' +
      'Revogue o coletor antigo na plataforma e tente de novo com o mesmo token.'
    );
  }
  if (code === 'ENROLL_RATE_LIMITED') {
    return 'Muitas tentativas de vínculo. Aguarde um minuto e tente de novo.';
  }
  if (code === 'ENROLL_UNREACHABLE') {
    return 'O coletor não alcançou este endereço. Confira o endereço e, no ambiente de desenvolvimento, o túnel.';
  }
  if (code === 'UNAUTHENTICATED' || code === 'DENIED') {
    return UNIFIED_INVITE_ERROR;
  }
  if (code === 'INVALID_REQUEST') {
    return 'Confira o endereço e o token e tente de novo.';
  }
  return 'Não foi possível falar com o Serviço de Rede. Confira o endereço e tente de novo.';
}

const STATE_KIND_BY_NAME: Record<string, NetworkServiceStateKind> = {
  REVOGADO: 'revoked',
  LIMITE: 'rate_limit',
  VERSAO: 'format_rejected',
  ERRO_CONTRATO: 'format_rejected',
  AUTENTICACAO: 'auth_error',
  ATLAS_FORA: 'outage',
  INDISPONIVEL: 'outage',
  FORA_DO_AR: 'outage',
};

const STATE_KIND_BY_CODE: Record<number, NetworkServiceStateKind> = {
  403: 'revoked',
  429: 'rate_limit',
  426: 'format_rejected',
  422: 'format_rejected',
  400: 'format_rejected',
  401: 'auth_error',
  503: 'outage',
};

export function classifyNetworkServiceState(
  status?: NetworkServiceStatus | null,
): NetworkServiceStateKind {
  if (!status || !status.linked) return 'unlinked';
  const byName = STATE_KIND_BY_NAME[(status.state || '').toUpperCase()];
  if (byName) return byName;
  const byCode = STATE_KIND_BY_CODE[status.last_status_code || 0];
  if (byCode) return byCode;
  if (status.last_error === 'NETWORK') return 'outage';
  return status.last_call_at ? 'sending' : 'pending';
}

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

export function formatHM(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

export function formatHMS(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
}

export function formatDMHM(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return `${pad2(d.getDate())}/${pad2(d.getMonth() + 1)} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

export function formatRelativeAge(iso?: string, nowMs = Date.now()): string {
  if (!iso) return '';
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return '';
  const diff = Math.max(0, Math.floor((nowMs - ts) / 1000));
  if (diff < 60) return `há ${diff} s`;
  if (diff < 3600) return `há ${Math.floor(diff / 60)} min`;
  return `há ${Math.floor(diff / 3600)} h`;
}

function formatRetryIn(iso?: string, nowMs = Date.now()): string {
  if (!iso) return 'em breve';
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return 'em breve';
  const diff = Math.max(1, Math.ceil((ts - nowMs) / 1000));
  if (diff < 60) return `em ${diff} s`;
  return `em ${Math.round(diff / 60)} min`;
}

export function formatCountBR(n: number): string {
  return n.toLocaleString('pt-BR');
}

const pendingLink: FormattedStatus = {
  tone: 'muted',
  main: 'Vinculada · aguardando o primeiro envio',
  detail: '',
};

export function formatNetworkServiceSituation(
  status: NetworkServiceStatus,
  nowMs: number,
): FormattedStatus {
  const kind = classifyNetworkServiceState(status);
  if (kind === 'pending') return pendingLink;
  if (kind === 'unlinked') {
    return { tone: 'muted', main: 'Não vinculada', detail: '' };
  }
  if (kind === 'sending') {
    const age = formatRelativeAge(status.last_call_at, nowMs);
    return {
      tone: 'on',
      main: 'Enviando',
      detail: age ? `última chamada ${age}` : 'aguardando primeira chamada',
    };
  }
  if (kind === 'outage') {
    const since = formatHM(status.state_since || status.last_call_at);
    const retry = formatRetryIn(status.next_attempt_at, nowMs);
    return {
      tone: 'aviso',
      main: `Serviço de Rede fora do ar desde ${since}`,
      detail: `guardando; nova tentativa ${retry}`,
    };
  }
  if (kind === 'rate_limit') {
    const at = formatHM(status.next_attempt_at);
    return {
      tone: 'aviso',
      main: 'Limite do Serviço de Rede',
      detail: `nova tentativa às ${at}, como ele pediu`,
    };
  }
  if (kind === 'format_rejected') {
    return {
      tone: 'off',
      main: 'O Serviço de Rede recusou o formato',
      detail: 'atualize o coletor',
    };
  }
  if (kind === 'revoked') {
    const when = formatDMHM(status.state_since || status.last_call_at);
    return {
      tone: 'off',
      main: `Revogado no Serviço de Rede em ${when}`,
      detail: 'nada é enviado',
    };
  }
  return {
    tone: 'off',
    main: 'Autenticação recusada no Serviço de Rede',
    detail: 'vincule de novo',
  };
}

function formatWaitingCount(status: NetworkServiceStatus): string {
  const waiting =
    (status.pending_events || 0) + (status.pending_session_changes || 0);
  const count = waiting > 0 ? waiting : status.queue_size || 0;
  if (count <= 0) return 'Nada pendente';
  return `${formatCountBR(count)} ${count === 1 ? 'item' : 'itens'} aguardando`;
}

export function formatNetworkServiceHealthRow(
  status: NetworkServiceStatus | null | undefined,
  nowMs: number,
): { tone: NetworkServiceTone; main: string; lines: string[] } {
  if (!status) {
    return { tone: 'muted', main: '—', lines: [] };
  }
  const kind = classifyNetworkServiceState(status);
  if (kind === 'pending')
    return {
      tone: 'muted',
      main: 'Aguardando',
      lines: ['Vinculada', 'Primeiro envio em seguida'],
    };
  if (kind === 'unlinked') {
    return { tone: 'muted', main: 'Não vinculada', lines: [] };
  }
  const queueText = formatWaitingCount(status);
  if (kind === 'sending') {
    const age = formatRelativeAge(status.last_call_at, nowMs);
    return {
      tone: 'on',
      main: 'Em dia',
      lines: age ? ['Última chamada ' + age, queueText] : [queueText],
    };
  }
  if (kind === 'outage') {
    return {
      tone: 'aviso',
      main: 'Fora do ar',
      lines: [
        queueText,
        'Nova tentativa ' + formatRetryIn(status.next_attempt_at, nowMs),
      ],
    };
  }
  if (kind === 'rate_limit') {
    return {
      tone: 'aviso',
      main: 'No limite',
      lines: ['Aguardando o horário pedido'],
    };
  }
  if (kind === 'format_rejected') {
    return {
      tone: 'off',
      main: 'Formato recusado',
      lines: ['Atualize o coletor'],
    };
  }
  if (kind === 'revoked') {
    return { tone: 'off', main: 'Revogado', lines: ['Nada é enviado'] };
  }
  return { tone: 'off', main: 'Sem autenticação', lines: [] };
}

export function formatLinkedSummary(status: NetworkServiceStatus): string {
  const when = formatDMHM(status.linked_at);
  if (when === '—') return '—';
  return status.linked_by ? `${when} por ${status.linked_by}` : when;
}

export function formatLastSentSummary(status: NetworkServiceStatus): string {
  const parts: string[] = [];
  if (status.last_sessions_at) {
    const count = formatCountBR(status.last_sessions_count || 0);
    parts.push(`Sessões às ${formatHMS(status.last_sessions_at)} (${count})`);
  }
  if (status.last_inventory_at) {
    const count = formatCountBR(status.last_inventory_count || 0);
    parts.push(
      `equipamentos às ${formatHM(status.last_inventory_at)} (${count})`,
    );
  }
  const ch = status.recent_session_changes_1m || 0;
  if (ch > 0 || parts.length > 0) {
    const word = ch === 1 ? 'mudança' : 'mudanças';
    parts.push(`${formatCountBR(ch)} ${word} de sessão no último minuto`);
  }
  return parts.length ? parts.join(' · ') : 'Nenhum envio concluído ainda';
}

export function formatQueueSummary(status: NetworkServiceStatus): string {
  const ev = status.pending_events || 0;
  const ch = status.pending_session_changes || 0;
  const kind = classifyNetworkServiceState(status);
  if (
    (status.queue_size || 0) === 0 &&
    !status.pending_sessions_at &&
    ev === 0 &&
    ch === 0
  ) {
    return 'Nada pendente';
  }
  const counts = `${formatCountBR(ev)} ${ev === 1 ? 'evento' : 'eventos'} e ${formatCountBR(ch)} ${ch === 1 ? 'mudança' : 'mudanças'}`;
  if (kind === 'revoked') {
    return `Guardada: ${counts} (até 7 dias)`;
  }
  if (status.pending_sessions_at) {
    return `Última foto das sessões às ${formatHM(status.pending_sessions_at)} · ${counts} aguardando (guarda até 7 dias)`;
  }
  return `${counts} aguardando (guarda até 7 dias)`;
}

function callWhatLabel(call: NetworkServiceRecentCall): string {
  switch (call.kind) {
    case 'SESSION_CHANGES':
      return 'Mudanças de sessão';
    case 'SESSIONS_SNAPSHOT':
      return call.part && call.parts
        ? `Foto das sessões (${call.part} de ${call.parts})`
        : 'Foto das sessões';
    case 'EVENTS':
      return 'Eventos';
    case 'INVENTORY':
      return 'Equipamentos, grupos e ligações';
    case 'LIVE_READ':
      return 'Leitura sob demanda';
    case 'MIXED':
      return 'Envio combinado';
    default:
      return 'Pulso';
  }
}

function formatSessionChangeItems(call: NetworkServiceRecentCall): string {
  if (call.changes === 1 && call.change_login) {
    const verb = call.change_kind === 'UP' ? 'voltou' : 'caiu';
    return `1 (${call.change_login} ${verb})`;
  }
  return formatCountBR(call.changes || 0);
}

function formatMixedItems(call: NetworkServiceRecentCall): string {
  const counts = [
    call.sessions,
    call.changes,
    call.events,
    call.equipment,
    call.live_reads,
  ];
  const total = counts.reduce<number>((sum, n) => sum + (n || 0), 0);
  return total > 0 ? formatCountBR(total) : '—';
}

function callItemsLabel(call: NetworkServiceRecentCall): string {
  switch (call.kind) {
    case 'SESSION_CHANGES':
      return formatSessionChangeItems(call);
    case 'SESSIONS_SNAPSHOT':
      return formatCountBR(call.sessions || 0);
    case 'EVENTS':
      return formatCountBR(call.events || 0);
    case 'INVENTORY':
      return [call.equipment, call.groups, call.links]
        .map((n) => formatCountBR(n || 0))
        .join(' · ');
    case 'LIVE_READ':
      return formatCountBR(call.live_reads || 0);
    case 'MIXED':
      return formatMixedItems(call);
    default:
      return '—';
  }
}

function callResultInfo(call: NetworkServiceRecentCall): {
  tone: NetworkServiceTone;
  text: string;
} {
  if (call.status_code === 200) return { tone: 'on', text: 'Aceito' };
  if (call.status_code === 0) return { tone: 'aviso', text: 'Sem resposta' };
  if (call.status_code === 503)
    return { tone: 'aviso', text: 'Fora do ar (503)' };
  if (call.status_code === 429) return { tone: 'aviso', text: 'Limite (429)' };
  if (call.status_code === 403) return { tone: 'off', text: 'Revogado (403)' };
  if (call.status_code === 401)
    return { tone: 'off', text: 'Sem autenticação (401)' };
  if (
    call.status_code === 422 ||
    call.status_code === 426 ||
    call.status_code === 400
  ) {
    return { tone: 'off', text: `Recusado (${call.status_code})` };
  }
  return { tone: 'aviso', text: `Falhou (${call.status_code})` };
}

export function formatRecentCall(
  call: NetworkServiceRecentCall,
): FormattedRecentCall {
  const res = callResultInfo(call);
  const secs = ((call.duration_ms || 0) / 1000).toFixed(1).replace('.', ',');
  return {
    time: formatHMS(call.at),
    what: callWhatLabel(call),
    items: callItemsLabel(call),
    resultTone: res.tone,
    resultText: res.text,
    duration: `${secs} s`,
  };
}
