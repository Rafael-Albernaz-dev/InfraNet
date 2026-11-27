import {
  CloseSecondaryWindows,
  CopyText,
  OpenExternalURL,
  OpenWindow,
  SetWindowTitle,
} from '../../../wailsjs/infradesktop/internal/adapters/presentation/app';

export const workspaceAPI = {
  openWindow: (route: string): Promise<string> => OpenWindow(route),
  setWindowTitle: (title: string): Promise<void> => SetWindowTitle(title),
  closeSecondaryWindows: (): Promise<void> => CloseSecondaryWindows(),
  copyText: async (text: string): Promise<string> => {
    try {
      const code = await CopyText(text);
      if (code === 'OK') return code;
    } catch {
      // Fallback to browser clipboard in tests or non-Wails environments.
    }
    try {
      await navigator.clipboard?.writeText(text);
      return 'OK';
    } catch {
      return 'CLIPBOARD_UNAVAILABLE';
    }
  },
  openExternalURL: (url: string): Promise<string> => OpenExternalURL(url),
};
