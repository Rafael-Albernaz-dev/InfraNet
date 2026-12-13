import type { AIAskJob, AIHistoryItem } from '../../platform/wails/aidiag';

export const AI_SUGGESTIONS = [
  'Por que este cliente caiu?',
  'O que mudou neste AP hoje?',
  'Quais equipamentos estão piorando?',
] as const;

export function scopeDisplayLabel(scope: string): string {
  if (scope.startsWith('evento:')) return scope.split('|', 2)[1] || 'Evento';
  if (scope === 'eventos') return 'Eventos das últimas 24 h';
  return scope || 'Toda a empresa';
}

export function defaultQuestionForScope(scope: string): string {
  if (scope.startsWith('evento:'))
    return 'Por que isto aconteceu e o que devo conferir?';
  if (scope === 'eventos') {
    return 'Tem alguma coisa ligando os eventos das últimas 24 h?';
  }
  if (scope) {
    return `O que aconteceu com ${scope} nas últimas 24 h?`;
  }
  return '';
}

function parseDurationSec(duration: string): number {
  const match = duration.match(/^(\d+)\s*s$/);
  return match ? Number(match[1]) : 0;
}

function historyJobState(status: string): AIAskJob['state'] {
  if (status === 'CANCELLED') return 'CANCELLED';
  if (status === 'OK') return 'SUCCEEDED';
  return 'FAILED';
}

export function historyItemToJob(item: AIHistoryItem): AIAskJob {
  const state = historyJobState(item.status);
  return {
    id: item.id,
    state,
    provider: item.provider || item.ai.toLowerCase(),
    provider_label: item.provider_label || item.ai,
    scope: item.scope,
    question: item.question,
    model: item.model,
    effort: item.effort,
    answer: item.answer || '',
    history_steps: item.steps || [],
    what_read: item.what_read,
    elapsed_sec: item.elapsed_sec ?? parseDurationSec(item.duration),
    completed_at: item.when,
    from_history: true,
  };
}

import {
  clearCachedAIJobs,
  getCachedAIJob as getRawCachedAIJob,
  setCachedAIJob as setRawCachedAIJob,
} from '../../shared/ai-job-cache';

export function getCachedAIJob(profile: string): AIAskJob | undefined {
  return getRawCachedAIJob<AIAskJob>(profile);
}

export function setCachedAIJob(profile: string, job: AIAskJob | undefined) {
  setRawCachedAIJob(profile, job);
}

export { clearCachedAIJobs };
