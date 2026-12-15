import {
  CopyAIAnswer,
  SaveAIAnswer,
  AIAskCancel,
  AIAskStart,
  AIAskStatus,
  AIBindingPreferences,
  AIBindingRemove,
  AIBindingSave,
  AIBindingTestStart,
  AIBindingTestStatus,
  AIHistory,
  AIStatus,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';

export type AIEffort = 'low' | 'medium' | 'high';

export type AIProviderStatus = {
  id: string;
  name: string;
  status: string;
  installed?: boolean;
  available: boolean;
};

export type AIBindingInput = {
  provider: string;
  model: string;
  effort: AIEffort;
};
export type AIBinding = AIBindingInput & { tested_at: string; test_ms: number };
export type AISettings = {
  providers: Record<string, AIBinding>;
  default: string;
  timeout_sec: number;
};

export type AIStatusResult = {
  code: string;
  clis: AIProviderStatus[];
  settings?: AISettings;
  tools?: string[];
  mcp_ready?: boolean;
};

export type AIBindingTest = {
  code: string;
  id: string;
  state: 'RUNNING' | 'FAILED' | 'SUCCEEDED';
  step: number;
  details: string[];
  answer?: string;
  error?: string;
  elapsed_ms: number;
};

export type AICitedEvent = {
  label: string;
  device_id?: string;
};

export type AIAskStep = {
  phase: 'prepare' | 'connect' | 'tool' | 'write';
  done: boolean;
  tool?: string;
  target?: string;
  window?: string;
  elapsed_ms: number;
};

export type AIAskJob = {
  history_error?: string;
  history_pending?: boolean;
  id: string;
  state: 'RUNNING' | 'SUCCEEDED' | 'CANCELLED' | 'FAILED';
  provider: string;
  provider_label: string;
  scope: string;
  question: string;
  model?: string;
  effort?: AIEffort;
  timeout_sec?: number;
  steps?: AIAskStep[];
  history_steps?: string[];
  from_history?: boolean;
  thought?: string;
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
  provider?: string;
  provider_label?: string;
  model?: string;
  effort?: AIEffort;
  scope: string;
  question: string;
  answer?: string;
  steps?: string[];
  what_read: string;
  duration: string;
  elapsed_sec?: number;
  status: string;
  result?: string;
  occurred_at: string;
};

export type AIHistoryResult = {
  error?: string;
  code: string;
  items: AIHistoryItem[];
};

export type AIAskStartInput = AIBindingInput & {
  profile: string;
  activation: string;
  scope: string;
  question: string;
};

export const aiDiagAPI = {
  copy: (profile: string, activation: string, id: string): Promise<string> =>
    CopyAIAnswer(profile, activation, id),
  save: (profile: string, activation: string, id: string): Promise<string> =>
    SaveAIAnswer(profile, activation, id),
  status: (): Promise<AIStatusResult> => AIStatus() as Promise<AIStatusResult>,
  askStart: (input: AIAskStartInput): Promise<AIAskResult> =>
    AIAskStart(input) as Promise<AIAskResult>,
  askStatus: (jobId: string): Promise<AIAskResult> =>
    AIAskStatus(jobId) as Promise<AIAskResult>,
  askCancel: (jobId: string): Promise<AIAskResult> =>
    AIAskCancel(jobId) as Promise<AIAskResult>,
  history: (profile: string, activation: string): Promise<AIHistoryResult> =>
    AIHistory(profile, activation) as Promise<AIHistoryResult>,
  bindingTest: (input: AIBindingInput): Promise<AIBindingTest> =>
    AIBindingTestStart(input) as Promise<AIBindingTest>,
  bindingTestStatus: (id: string): Promise<AIBindingTest> =>
    AIBindingTestStatus(id) as Promise<AIBindingTest>,
  bindingSave: (id: string) => AIBindingSave(id),
  bindingRemove: (provider: string) => AIBindingRemove(provider),
  bindingPreferences: (provider: string, timeout: number) =>
    AIBindingPreferences(provider, timeout),
};
