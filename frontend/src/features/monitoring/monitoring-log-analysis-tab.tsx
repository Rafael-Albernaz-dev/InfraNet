import { useState } from 'react';
import {
  monitoringSeriesAPI,
  type MonitoringLogAnalysisData,
} from '../../platform/wails/monitoring';
import { formatDate } from '../equipment/network-format';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { StackedBars } from '../../shared/ui/StackedBars';
import { Tabs } from '../../shared/ui/Tabs';
import { formatPtNum } from './monitoring-series-format';

type Period = '24h' | '7d' | '30d';
type LogNav = (filter?: { category?: string; query?: string }) => void;

const LOG_PERIODS: [Period, string][] = [
  ['24h', '24 h'],
  ['7d', '7 dias'],
  ['30d', '30 dias'],
];

function LogPeaksBlock({
  data,
  onOpenLog,
}: {
  data: MonitoringLogAnalysisData;
  onOpenLog?: LogNav;
}) {
  return (
    <DataBlock
      title="Picos"
      source="comparado com o normal do mesmo horário (7 dias)"
      age="a cada 10 s"
      data={{
        state: data.peaks.length ? 'ready' : 'empty',
        message: 'Nenhum pico acima do normal do horário no período.',
        content: (
          <DataTable tableId="mon-log-peaks">
            <thead>
              <tr>
                <th>Quando</th>
                <th>Categoria</th>
                <th>Linhas</th>
                <th>Normal para o horário</th>
                <th>O que mais apareceu</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {data.peaks.map((p) => (
                <tr key={`${p.from_unix}-${p.category}`}>
                  <td>{p.when}</td>
                  <td>{p.cat_label}</td>
                  <td>
                    <span className="st-off">{p.count}</span>
                  </td>
                  <td>{formatPtNum(p.normal_avg, 0)}</td>
                  <td>{p.top_sample}</td>
                  <td>
                    <Button
                      onClick={() => onOpenLog?.({ category: p.category })}
                    >
                      Ver no Log
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}

function LogCPEDisconnectsBlock({
  data,
  onOpenLog,
}: {
  data: MonitoringLogAnalysisData;
  onOpenLog?: LogNav;
}) {
  const rows = data.cpe_disconnects || [];
  return (
    <DataBlock
      title="Desconexões de CPE por motivo"
      source="log do AP"
      age="a cada 10 s"
      data={{
        state: rows.length > 0 ? 'ready' : 'empty',
        message: 'Nenhuma desconexão de CPE registrada nas últimas 24 h.',
        content: (
          <DataTable tableId="mon-log-cpe-disc">
            <thead>
              <tr>
                <th>Motivo</th>
                <th>Vezes 24 h</th>
                <th>CPEs</th>
                <th>Pior</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((d) => (
                <tr key={d.reason}>
                  <td>{d.reason}</td>
                  <td>{d.count_24h}</td>
                  <td>{d.cpe_count}</td>
                  <td>{d.worst_cpe}</td>
                  <td>
                    <Button
                      onClick={() => onOpenLog?.({ query: d.filter_key })}
                    >
                      Ver no Log
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}

function LogRecurrencesBlock({
  data,
  onOpenLog,
}: {
  data: MonitoringLogAnalysisData;
  onOpenLog?: LogNav;
}) {
  return (
    <DataBlock
      title="Recorrências"
      source="mesma mensagem repetida no período"
      age="a cada 10 s"
      data={{
        state: data.recurrences.length ? 'ready' : 'empty',
        message: 'Nenhuma mensagem recorrente no período.',
        content: (
          <DataTable tableId="mon-log-recurrences">
            <thead>
              <tr>
                <th>Mensagem (agrupada)</th>
                <th>Categoria</th>
                <th>Vezes</th>
                <th>Primeira</th>
                <th>Última</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {data.recurrences.map((r) => (
                <tr key={`${r.category}-${r.pattern}`}>
                  <td>{r.pattern}</td>
                  <td>{r.cat_label}</td>
                  <td>{r.count}</td>
                  <td>{formatDate(r.first_at)}</td>
                  <td>{formatDate(r.last_at)}</td>
                  <td>
                    <Button onClick={() => onOpenLog?.({ query: r.pattern })}>
                      Ver no Log
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}

function LogLoginFailuresBlock({
  data,
  onOpenLog,
}: {
  data: MonitoringLogAnalysisData;
  onOpenLog?: LogNav;
}) {
  return (
    <DataBlock
      title="Falhas de login"
      source="Segurança e acesso"
      age="a cada 10 s"
      data={{
        state: data.login_failures.length ? 'ready' : 'empty',
        message: 'Nenhuma falha de login nas últimas 24 h.',
        content: (
          <>
            <DataTable tableId="mon-log-login-fail">
              <thead>
                <tr>
                  <th>Origem</th>
                  <th>Usuário</th>
                  <th>Por onde</th>
                  <th>Tentativas 24 h</th>
                  <th>Última</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {data.login_failures.map((f) => (
                  <tr key={`${f.source}-${f.user}-${f.via}`}>
                    <td>{f.source}</td>
                    <td>{f.user}</td>
                    <td>{f.via}</td>
                    <td>
                      <span className={f.count_24h >= 5 ? 'st-off' : undefined}>
                        {f.count_24h}
                      </span>
                    </td>
                    <td>{formatDate(f.last_at)}</td>
                    <td>
                      <Button onClick={() => onOpenLog?.({ query: f.source })}>
                        Ver no Log
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </DataTable>
            <p className="muted">
              Inclui quem tenta entrar no equipamento (ex.: SGP com senha
              errada). Os acessos do próprio InfraNet seguem o filtro
              &quot;Mostrar&quot; do Log.
            </p>
          </>
        ),
      }}
    />
  );
}

function LogAnalysisBody({
  result,
  period,
  isAP,
  onPeriod,
  onOpenLog,
  onRetry,
}: {
  result?: { code: string; data?: MonitoringLogAnalysisData };
  period: Period;
  isAP?: boolean;
  onPeriod: (p: Period) => void;
  onOpenLog?: LogNav;
  onRetry: () => void;
}) {
  if (!result) {
    return (
      <DataBlock
        title="Linhas de log por categoria"
        source="log do equipamento (classificado)"
        age="a cada 10 s"
        data={{ state: 'loading' }}
      />
    );
  }
  if (result.code !== 'OK' || !result.data) {
    return (
      <DataBlock
        title="Linhas de log por categoria"
        source="log do equipamento (classificado)"
        data={{
          state: 'failed',
          reason: 'Não foi possível carregar a análise de log.',
          technical: result.code,
          retry: onRetry,
        }}
      />
    );
  }
  const data = result.data;
  return (
    <>
      <DataBlock
        title="Linhas de log por categoria"
        source="log do equipamento (classificado)"
        age="a cada 10 s"
        data={{
          state: 'ready',
          content: (
            <>
              <Tabs
                label="Período da análise de log"
                sub
                items={LOG_PERIODS}
                value={period}
                onChange={(p) => onPeriod(p as Period)}
              />
              <StackedBars
                categories={data.categories}
                bars={data.bars}
                labelStride={period === '7d' ? 1 : 3}
                ariaLabel={`Linhas de log por categoria, ${period}`}
                liveText="Ao vivo · a cada 10 s"
              />
              <p className="muted mon-lb-note">
                Linhas agrupadas pelo classificador (as repetidas contam uma vez
                por minuto). Passe o mouse para ver a hora; clique numa linha
                das tabelas para abrir o Log no mesmo filtro.
              </p>
            </>
          ),
        }}
      />
      <div className="sp10" />
      <LogPeaksBlock data={data} onOpenLog={onOpenLog} />
      {isAP && (
        <>
          <div className="sp10" />
          <LogCPEDisconnectsBlock data={data} onOpenLog={onOpenLog} />
        </>
      )}
      <div className="sp10" />
      <LogRecurrencesBlock data={data} onOpenLog={onOpenLog} />
      <div className="sp10" />
      <LogLoginFailuresBlock data={data} onOpenLog={onOpenLog} />
    </>
  );
}

export function MonitoringLogAnalysisTab({
  profile,
  activation,
  deviceId,
  isAP,
  onOpenLog,
}: {
  profile: string;
  activation: string;
  deviceId: string;
  isAP?: boolean;
  onOpenLog?: LogNav;
}) {
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  const [period, setPeriod] = useState<Period>('24h');
  const [result, setResult] = useState<{
    code: string;
    data?: MonitoringLogAnalysisData;
  }>();
  const [retryTick, setRetryTick] = useState(0);

  useScreenRead({
    doc: host?.ownerDocument,
    enabled: Boolean(profile && deviceId),
    scope: `mlog|${profile}|${activation}|${deviceId}|${period}|${retryTick}`,
    cadence: 10000,
    read: async (current) => {
      try {
        const res = await monitoringSeriesAPI.logAnalysis(
          profile,
          activation,
          deviceId,
          period,
        );
        if (current()) setResult(res);
      } catch {
        if (current()) setResult({ code: 'SERVICE_UNAVAILABLE' });
      }
    },
  });

  return (
    <div ref={setHost}>
      <LogAnalysisBody
        result={result}
        period={period}
        isAP={isAP}
        onPeriod={setPeriod}
        onOpenLog={onOpenLog}
        onRetry={() => setRetryTick((n) => n + 1)}
      />
    </div>
  );
}
