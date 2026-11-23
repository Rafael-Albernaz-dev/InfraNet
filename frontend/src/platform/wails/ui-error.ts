import { ReportUIError } from '../../../wailsjs/go/presentation/App';

export async function reportUIError(
  screen: string,
  value: unknown,
  block = '',
) {
  const error = value instanceof Error ? value : undefined;
  const message =
    error?.message ?? (typeof value === 'string' ? value : 'Erro sem mensagem');
  await ReportUIError(
    screen,
    block,
    error?.name || 'Error',
    message,
    error?.stack || '',
  );
}
