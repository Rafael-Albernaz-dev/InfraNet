import type { AIEffort } from '../../platform/wails/aidiag';

export const models: Record<string, { id: string; name: string }[]> = {
  claude: [
    { id: 'sonnet', name: 'Sonnet' },
    { id: 'opus', name: 'Opus' },
    { id: 'haiku', name: 'Haiku' },
  ],
  codex: [
    { id: '', name: 'Padrão da CLI' },
    { id: 'gpt-6.2-sol', name: 'gpt-6.2-sol' },
  ],
  agy: [{ id: '', name: 'Padrão da CLI' }],
};

export const effortLabels: Record<AIEffort, string> = {
  low: 'Baixo',
  medium: 'Médio',
  high: 'Alto',
};

export function defaultModel(provider: string) {
  return models[provider]?.[0]?.id ?? '';
}

export function modelLabel(provider: string, model: string) {
  return models[provider]?.find((item) => item.id === model)?.name ?? model;
}
