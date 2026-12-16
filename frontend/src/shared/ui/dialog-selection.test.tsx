import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { Dialog } from './Dialog';
it('keeps a dialog open when a selection ends outside', () => {
  const close = vi.fn();
  render(
    <Dialog title="IP" close={close}>
      Endereço
    </Dialog>,
  );
  const panel = screen.getByRole('dialog');
  const bg = panel.parentElement!;
  fireEvent.mouseDown(panel);
  fireEvent.mouseUp(bg);
  fireEvent.click(bg);
  expect(close).not.toHaveBeenCalled();
  fireEvent.mouseDown(bg);
  fireEvent.click(bg);
  expect(close).toHaveBeenCalledOnce();
});
