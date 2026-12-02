import {
  AIAskCancel,
  AIAskStart,
  AIAskStatus,
  AIHistory,
  AIStatus,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';

export type AIProviderStatus = {
  id: string;
  name: string;
  status: string;
  available: boolean;
};

export type AIStatusResult = {
  code: string;
  clis: AIProviderStatus[];
};

export type AICitedEvent = {
  label: string;
  device_id?: string;
};

export type AIAskJob = {
  id: string;
  state: 'RUNNING' | 'SUCCEEDED' | 'CANCELLED' | 'FAILED';
  provider: string;
  provider_label: string;
  scope: string;
  question: string;
  answer?: string;
  cited_events?: AICitedEvent[];
  what_read?: string;
  elapsed_sec: number;
  completed_at?: string;
  error?: string;
};

export type AIAskResult = {
  code: string;
  job?: AIAskJob;
};

export type AIHistoryItem = {
  id: string;
  when: string;
  who: string;
  ai: string;
  scope: string;
  question: string;
  what_read: string;
  duration: string;
  status: string;
  occurred_at: string;
};

export type AIHistoryResult = {
  code: string;
  items: AIHistoryItem[];
};

export type AIAskStartInput = {
  profile: string;
  activation: string;
  provider: string;
  model: string;
  scope: string;
  question: string;
};

export const aiDiagAPI = {
  status: (): Promise<AIStatusResult> => AIStatus() as Promise<AIStatusResult>,
  askStart: (input: AIAskStartInput): Promise<AIAskResult> =>
    AIAskStart(
      input.profile,
      input.activation,
      input.provider,
      input.model,
      input.scope,
      input.question,
    ) as Promise<AIAskResult>,
  askStatus: (jobId: string): Promise<AIAskResult> =>
    AIAskStatus(jobId) as Promise<AIAskResult>,
  askCancel: (jobId: string): Promise<AIAskResult> =>
    AIAskCancel(jobId) as Promise<AIAskResult>,
  history: (profile: string, activation: string): Promise<AIHistoryResult> =>
    AIHistory(profile, activation) as Promise<AIHistoryResult>,
};
