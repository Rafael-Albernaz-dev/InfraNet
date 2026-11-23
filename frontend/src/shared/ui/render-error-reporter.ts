import { createContext } from 'react';

export const RenderErrorReporter = createContext<
  (error: unknown, block?: string, screen?: string) => void
>(() => {});
