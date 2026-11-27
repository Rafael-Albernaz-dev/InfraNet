import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';

export type { Terminal };

export function createEmulator(host: HTMLDivElement, readOnly = false) {
  const styles = getComputedStyle(host);
  const emulator = new Terminal({
    fontSize: 13,
    scrollback: 2500,
    cols: 120,
    rows: 32,
    cursorBlink: !readOnly,
    disableStdin: readOnly,
    allowProposedApi: false,
    theme: {
      background: styles.getPropertyValue('--console-bg').trim(),
      foreground: styles.getPropertyValue('--console-fg').trim(),
    },
  });
  const fit = new FitAddon();
  emulator.loadAddon(fit);
  emulator.open(host);
  const resize = new ResizeObserver(() => fit.fit());
  resize.observe(host);
  const refocus = () => {
    if (host.ownerDocument.activeElement === host.ownerDocument.body)
      emulator.focus();
  };
  host.ownerDocument.defaultView?.addEventListener('focus', refocus);
  emulator.attachCustomKeyEventHandler((event) => {
    if (
      event.type !== 'keydown' ||
      !event.ctrlKey ||
      event.key.toLowerCase() !== 'c' ||
      !emulator.hasSelection()
    )
      return true;
    if (!navigator.clipboard) return false;
    event.preventDefault();
    void navigator.clipboard
      .writeText(emulator.getSelection())
      .catch(() => undefined);
    return false;
  });
  return {
    emulator,
    dispose: () => {
      resize.disconnect();
      host.ownerDocument.defaultView?.removeEventListener('focus', refocus);
      emulator.dispose();
    },
  };
}

export function base64(bytes: Uint8Array) {
  return btoa(String.fromCharCode(...bytes));
}

export function fromBase64(data: string) {
  return Uint8Array.from(atob(data), (char) => char.charCodeAt(0));
}
