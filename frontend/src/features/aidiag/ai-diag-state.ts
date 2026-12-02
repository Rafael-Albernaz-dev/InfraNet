import type { AIAskJob } from '../../platform/wails/aidiag';

export const AI_SUGGESTIONS = [
  'Por que este cliente caiu?',
  'O que mudou neste AP hoje?',
  'Quais equipamentos estão piorando?',
] as const;

export function scopeDisplayLabel(scope: string): string {
  if (scope === 'eventos') return 'Eventos das últimas 24 h';
  return scope || 'Toda a empresa';
}

export function defaultQuestionForScope(scope: string): string {
  if (scope === 'eventos') {
    return 'Tem alguma coisa ligando os eventos das últimas 24 h?';
  }
  if (scope) {
    return `O que aconteceu com ${scope} nas últimas 24 h?`;
  }
  return '';
}

const activeJobs = new Map<string, AIAskJob>();

export function getCachedAIJob(profile: string): AIAskJob | undefined {
  return activeJobs.get(profile);
}

export function setCachedAIJob(profile: string, job: AIAskJob | undefined) {
  if (!job) {
    activeJobs.delete(profile);
    return;
  }
  activeJobs.set(profile, job);
}

export function clearCachedAIJobs() {
  activeJobs.clear();
}
