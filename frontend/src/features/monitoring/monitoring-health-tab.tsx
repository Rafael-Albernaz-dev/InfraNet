import { useState } from 'react';
import type {
  MonitoringSeriesKind,
  MonitoringWindow,
} from '../../platform/wails/monitoring';
import { Tabs } from '../../shared/ui/Tabs';
import { MonitoringSeriesCard } from './monitoring-series-card';
import {
  MONITORING_WINDOWS,
  type ActiveChartRange,
} from './monitoring-series-format';

type Props = {
  profile: string;
  activation: string;
  deviceId: string;
  onActiveRange?: (range: ActiveChartRange) => void;
  onOpenLog?: () => void;
};

const healthSeries: [MonitoringSeriesKind, string][] = [
  ['cpu', 'CPU'],
  ['mem', 'Memória em uso'],
  ['temp', 'Temperatura'],
  ['volt', 'Tensão de entrada'],
];

export function MonitoringHealthTab(props: Props) {
  const [period, setPeriod] = useState<MonitoringWindow>('24h');
  return (
    <div>
      <Tabs
        label="Período de Saúde"
        sub
        items={MONITORING_WINDOWS}
        value={period}
        onChange={(next) => setPeriod(next as MonitoringWindow)}
      />
      <div className="grid chart-grid">
        {healthSeries.map(([kind, title], index) => (
          <MonitoringSeriesCard
            {...props}
            key={kind}
            kind={kind}
            title={title}
            period={period}
            onActiveRange={index === 0 ? props.onActiveRange : undefined}
          />
        ))}
      </div>
      <p className="muted">
        ↻ Reinício · ✎ Mudança de configuração · ■ Sem resposta. As marcas levam
        ao Log. Variações de CPU e tensão aparecem em Eventos.
      </p>
    </div>
  );
}
