import { render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { SessionLinkSummary } from './session-link-summary';

it('shows saved AP and CPE readings without inventing missing fields', () => {
  const open = vi.fn();
  render(
    <SessionLinkSummary
      link={{ ap_id: 'ap-fixture', cpe_id: 'cpe-fixture' } as never}
      enlace={
        {
          station_signal: {
            rx: -65,
            tx: -57,
            seen: true,
            at: new Date().toISOString(),
          },
        } as never
      }
      names={{ 'ap-fixture': 'AP sintético', 'cpe-fixture': 'CPE sintética' }}
      reading={
        {
          compatible: true,
          metrics: [
            { name: 'signal', value: -58, unit: 'dBm', quality: 'observed' },
            { name: 'ccq', value: 92, unit: '%', quality: 'observed' },
            { name: 'rate_tx', value: 117, unit: 'Mbps', quality: 'observed' },
            { name: 'rate_rx', value: 130, unit: 'Mbps', quality: 'observed' },
          ],
        } as never
      }
      open={open}
    />,
  );
  expect(
    screen.getByText('Sinal (TX/RX)').nextElementSibling,
  ).toHaveTextContent('-57 / -65 dBm');
  expect(screen.queryByText('-58 dBm')).not.toBeInTheDocument();
  expect(screen.getByText('92%')).toBeVisible();
  expect(screen.getByText('117/130 Mbps')).toBeVisible();
  screen.getByText('AP sintético').click();
  expect(open).toHaveBeenCalledWith('ap-fixture');
});
it('marks absent or incompatible radio readings as not informed', () => {
  render(
    <SessionLinkSummary
      link={{ ap_id: 'ap-fixture', cpe_id: 'cpe-fixture' } as never}
      names={{}}
      reading={undefined}
    />,
  );
  expect(
    screen.getByText('Sinal (TX/RX)').nextElementSibling,
  ).toHaveTextContent('—');
  for (const label of ['SNR', 'CCQ', 'Taxas (TX/RX)', 'CPE', 'IP da CPE']) {
    expect(
      screen.getByText(label, { selector: 'dt' }).nextElementSibling,
    ).toHaveTextContent('Não informado nesta leitura');
  }
});
