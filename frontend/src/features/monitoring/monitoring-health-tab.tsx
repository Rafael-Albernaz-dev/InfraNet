import { MonitoringSeriesCard } from './monitoring-series-card';
import type { ActiveChartRange } from './monitoring-series-format';

type Props = {
  profile: string;
  activation: string;
  deviceId: string;
  onActiveRange?: (range: ActiveChartRange) => void;
  onOpenLog?: () => void;
};

export function MonitoringHealthTab({
  profile,
  activation,
  deviceId,
  onActiveRange,
  onOpenLog,
}: Props) {
  return (
    <div>
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={deviceId}
        kind="cpu"
        title="CPU"
        onActiveRange={onActiveRange}
        onOpenLog={onOpenLog}
      />
      <div className="sp10" />
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={deviceId}
        kind="mem"
        title="Memória em uso"
        onOpenLog={onOpenLog}
      />
      <div className="sp10" />
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={deviceId}
        kind="temp"
        title="Temperatura"
        onOpenLog={onOpenLog}
      />
      <div className="sp10" />
      <MonitoringSeriesCard
        profile={profile}
        activation={activation}
        deviceId={deviceId}
        kind="volt"
        title="Tensão de entrada"
        onOpenLog={onOpenLog}
      />
      <p className="muted">
        Variação grande (ex.: tensão caindo 1,5 V em 1 min, CPU subindo 40
        pontos) vira evento e aparece marcada aqui e em Eventos. Campo que a
        versão não informa aparece como &quot;—&quot; com &quot;Esta versão não
        informa&quot;.
      </p>
    </div>
  );
}
