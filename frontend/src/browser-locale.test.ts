import { afterEach, expect, it, vi } from 'vitest';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

it.each([
  ['C', ['C'], 'pt-BR', ['pt-BR']],
  ['en-US', ['en-US', 'pt-BR'], 'en-US', ['en-US', 'pt-BR']],
] as const)(
  'initializes chart formatting when the browser reports %s',
  async (language, languages, expectedLanguage, expectedLanguages) => {
    vi.stubGlobal('navigator', { language, languages });

    await import('./browser-locale');

    expect(() => new Intl.NumberFormat(navigator.language)).not.toThrow();
    expect(navigator.language).toBe(expectedLanguage);
    expect(navigator.languages).toEqual(expectedLanguages);
  },
);
