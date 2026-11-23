import './browser-locale';
import React from 'react';
import ReactDOM from 'react-dom/client';
import App from './app/App';
import { RenderErrorReporter } from './shared/ui/render-error-reporter';
import { ErrorBoundary } from './shared/ui/ErrorBoundary';
import { reportUIError } from './platform/wails/ui-error';

const mount = document.getElementById('root')!;
const report = (error: unknown, block?: string, screen?: string) => {
  const active =
    mount.querySelector<HTMLElement>('[data-route]')?.dataset.route;
  void reportUIError(screen || active || 'access', error, block).catch(
    () => {},
  );
};

window.addEventListener('error', (event) =>
  report(event.error ?? event.message),
);
window.addEventListener('unhandledrejection', (event) => report(event.reason));

ReactDOM.createRoot(mount).render(
  <React.StrictMode>
    <RenderErrorReporter.Provider value={report}>
      <ErrorBoundary>
        <App />
      </ErrorBoundary>
    </RenderErrorReporter.Provider>
  </React.StrictMode>,
);
