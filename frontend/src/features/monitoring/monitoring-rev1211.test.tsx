import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { monitoringSeriesAPI } from '../../platform/wails/monitoring';
import { aiDiagAPI } from '../../platform/wails/aidiag';
import { pppoeReadAPI } from '../../platform/wails/pppoe';
import { MonitoringAIBar } from './monitoring-ai-bar';
import { MonitoringSeriesCard } from './monitoring-series-card';
import { MonitoringLogAnalysisTab } from './monitoring-log-analysis-tab';
import { MonitoringAPCapacityTab } from './monitoring-ap-capacity-tab';
import { DeviceMonitoring } from '../pppoe/device-monitoring';

vi.mock('../../shared/ui/Chart', () => ({
  Chart: ({ label }: { label: string }) => (
    <div data-testid="mock-chart">{label}</div>
  ),
}));

describe('L-MONITORAMENTO rev 12.11 UI', () => {
  it('renders all 7 concentrator monitoring sub-tabs without manual Atualizar', async () => {
    vi.spyOn(monitoringSeriesAPI, 'series').mockResolvedValue({
      code: 'OK',
      profile_id: 'p1',
      activation_id: 'a1',
      data: {
        device_id: 'd1',
        kind: 'sessions',
        window: '24h',
        step_sec: 60,
        points: [{ at: 1700000000, avg: 120, min: 115, max: 125, samples: 1 }],
        stats: { now: 120, avg: 120, p95: 120, max: 125, min: 115, gaps: 0 },
        markers: [],
        supported: true,
      },
    });
    vi.spyOn(aiDiagAPI, 'status').mockResolvedValue({ code: 'OK', clis: [] });
    vi.spyOn(aiDiagAPI, 'history').mockResolvedValue({ code: 'OK', items: [] });

    render(
      <DeviceMonitoring
        profile="p1"
        activation="a1"
        device={{
          id: 'd1',
          name: 'RB-31',
          address: '192.0.2.1',
          port: 22,
          transport: 'SSH'.toLowerCase(),
          credential_id: 'c1',
          trust_origin: 'manual',
          block: 'concentrator',
          role: 'concentrator',
          active: true,
          revision: 1,
          fingerprint: 'fp',
        }}
      />,
    );

    for (const label of [
      'Sessões',
      'Tráfego',
      'Interfaces',
      'Disponibilidade',
      'Clientes que mais caem',
      'Saúde',
      'Análise de log',
    ]) {
      expect(screen.getByRole('tab', { name: label })).toBeTruthy();
    }
    expect(screen.queryByText(/Atualização sob demanda/i)).toBeNull();
    expect(
      screen.queryByRole('button', { name: /Reabrir série local/i }),
    ).toBeNull();
  });

  it('shows unsupported reason with em-dash for AirOS/WOM series', async () => {
    vi.spyOn(monitoringSeriesAPI, 'series').mockResolvedValue({
      code: 'OK',
      profile_id: 'p1',
      activation_id: 'a1',
      data: {
        device_id: 'ap-airos',
        kind: 'ap_signal',
        window: '24h',
        step_sec: 60,
        points: [],
        stats: { gaps: 0 },
        markers: [],
        supported: false,
        unsupported_reason:
          'Esta versão/família ainda não é lida continuamente',
      },
    });
    render(
      <MonitoringSeriesCard
        profile="p1"
        activation="a1"
        deviceId="ap-airos"
        kind="ap_signal"
        title="Sinal médio e ruído"
      />,
    );
    expect(
      await screen.findByText(
        /Esta versão\/família ainda não é lida continuamente/i,
      ),
    ).toBeTruthy();
  });

  it('only triggers AI diagnosis on click and warns when no AI is bound', async () => {
    const askSpy = vi
      .spyOn(aiDiagAPI, 'askStart')
      .mockResolvedValue({ code: 'OK' });
    vi.spyOn(aiDiagAPI, 'status').mockResolvedValue({ code: 'OK', clis: [] });
    vi.spyOn(aiDiagAPI, 'history').mockResolvedValue({ code: 'OK', items: [] });

    render(
      <MonitoringAIBar
        profile="p1"
        activation="a1"
        deviceName="RB-31"
        activeRange={{ title: 'CPU', window: '24h' }}
      />,
    );

    expect(askSpy).not.toHaveBeenCalled();
    fireEvent.click(
      screen.getByRole('button', { name: /Diagnosticar este equipamento/i }),
    );
    expect(await screen.findByText(/Nenhuma IA vinculada/i)).toBeTruthy();
    expect(askSpy).not.toHaveBeenCalled();
  });
});

describe('L-MONITORAMENTO log analysis and AP capacity', () => {
  it('renders log analysis categories, peaks, login failures and AP capacity formula', async () => {
    vi.spyOn(monitoringSeriesAPI, 'logAnalysis').mockResolvedValue({
      code: 'OK',
      profile_id: 'p1',
      activation_id: 'a1',
      data: {
        device_id: 'ap1',
        period: '24h',
        categories: [
          {
            key: 'radio',
            label: 'Rádio (desconexão de CPE)',
            token: '--chart-down',
            total: 12,
          },
        ],
        bars: [
          { at: 1700000000, label: '23h', counts: { radio: 12 }, total: 12 },
        ],
        peaks: [
          {
            when: '23:00–00:00',
            from_unix: 1700000000,
            to_unix: 1700003600,
            category: 'security',
            cat_label: 'Segurança e acesso',
            count: 19,
            normal_avg: 3,
            top_sample: 'login failure',
          },
        ],
        recurrences: [],
        login_failures: [
          {
            source: '192.0.2.77',
            user: 'admin',
            via: 'SSH',
            count_24h: 19,
            last_at: '2026-12-07T23:58:00Z',
          },
        ],
        cpe_disconnects: [
          {
            reason: 'sinal fraco (signal strength)',
            count_24h: 37,
            cpe_count: 4,
            worst_cpe: 'cliente-0016',
            filter_key: 'signal strength',
          },
        ],
      },
    });
    vi.spyOn(monitoringSeriesAPI, 'apCapacity').mockResolvedValue({
      code: 'OK',
      profile_id: 'p1',
      activation_id: 'a1',
      data: {
        device_id: 'ap1',
        throughput_now_mbps: 112,
        throughput_p95_mbps: 148,
        capacity_est_mbps: 210,
        peak_usage_pct: 70,
        airtime_pct: 64,
        clients_now: 18,
        headroom_clients: 2,
        channel_width_mhz: 20,
        efficiency: 0.62,
        clients: [],
        supported: true,
      },
    });

    const { unmount } = render(
      <MonitoringLogAnalysisTab
        profile="p1"
        activation="a1"
        deviceId="ap1"
        isAP
      />,
    );
    expect(await screen.findByText(/192\.0\.2\.77/)).toBeTruthy();
    expect(screen.getByText(/sinal fraco/)).toBeTruthy();
    unmount();

    render(
      <MonitoringAPCapacityTab profile="p1" activation="a1" deviceId="ap1" />,
    );
    expect(await screen.findByText(/Como calculamos/i)).toBeTruthy();
    expect(
      screen.getByText(/cerca de 2 clientes no perfil atual/i),
    ).toBeTruthy();
  });
});

describe('L-MONITORAMENTO live <=2s reads', () => {
  it('updates Agora value in <=2s via existing conc-summary read when Ao vivo is active', async () => {
    vi.spyOn(monitoringSeriesAPI, 'series').mockResolvedValue({
      code: 'OK',
      profile_id: 'p1',
      activation_id: 'a1',
      data: {
        device_id: 'd1',
        kind: 'cpu',
        window: '10m',
        step_sec: 10,
        points: [{ at: 1700000000, avg: 22, min: 20, max: 25, samples: 1 }],
        stats: { now: 22, avg: 22, p95: 25, max: 25, min: 20, gaps: 0 },
        markers: [],
        supported: true,
      },
    });
    vi.spyOn(pppoeReadAPI, 'start').mockResolvedValue({
      code: 'OK',
      profile_id: 'p1',
      activation_id: 'a1',
      data: { total: 1, job: { id: 'job-rt-1', state: 'RUNNING', code: 'OK' } },
    } as Awaited<ReturnType<typeof pppoeReadAPI.start>>);
    vi.spyOn(pppoeReadAPI, 'status').mockResolvedValue({
      code: 'OK',
      profile_id: 'p1',
      activation_id: 'a1',
      data: {
        total: 1,
        job: { id: 'job-rt-1', state: 'SUCCEEDED', code: 'OK' },
        read: {
          scope: 'conc-summary',
          started_at: '',
          ended_at: '',
          duration_ns: 0,
          rows: [
            {
              kind: 'summary',
              uptime: { known: false, min: 0, max: 0 },
              concentrator: { fields: { cpu: '67' } },
            },
          ],
        },
      },
    } as unknown as Awaited<ReturnType<typeof pppoeReadAPI.status>>);

    const { unmount } = render(
      <MonitoringSeriesCard
        profile="p1"
        activation="a1"
        deviceId="d1"
        deviceRevision={3}
        kind="cpu"
        title="CPU"
        defaultWindow="10m"
      />,
    );
    expect(await screen.findByText('67 %')).toBeTruthy();
    expect(pppoeReadAPI.start).toHaveBeenCalledWith(
      'p1',
      'a1',
      'd1',
      expect.stringMatching(/^mon-rt-conc-summary-/),
      'conc-summary',
      '',
      [],
      3,
    );
    unmount();
  });
});
