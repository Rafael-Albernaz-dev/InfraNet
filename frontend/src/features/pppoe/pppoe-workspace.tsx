import { PPPReadingAge } from './ppp-reading-age';
import { PPPCatalogPanel } from './ppp-catalog-panel';
import { PPPHistoryPanel } from './ppp-history-panel';
import { usePPPCatalogRefresh } from './use-ppp-catalog-refresh';
import { PPPoEHeader, PPPoEStatusBanners } from './pppoe-header';
import { observationReadingStatus } from './pppoe-observation-state';
import { PPPoETabContent } from './pppoe-observation-view';
import type { PPPoETab } from './pppoe-state';
import { readingUpdateState } from '../equipment/reading-update-state';
import { DataBlock } from '../../shared/ui/DataBlock';
const PPPOE_TABS: readonly [PPPoETab, string][] = [
  ['sessions', 'Sessões PPPoE'],
  ['catalog', 'VLANs e serviços'],
  ['radius', 'RADIUS'],
  ['monitoring', 'Monitoramento'],
];
type WorkspaceProps = Parameters<typeof PPPoETabContent>[0] & {
  section: 'sessions' | 'services';
  embedded?: boolean;
  onTabChange?: (tab: PPPoETab) => void;
};
function ObservationBlock(p: WorkspaceProps) {
  const {
    s,
    refs,
    disabled,
    openEquipment,
    onOpenSession: openSession,
    onFocusOrigin: rememberFocus,
  } = p;
  if (s.tab === 'catalog' || s.tab === 'radius')
    return <PPPoETabContent {...p} />;
  return (
    <DataBlock
      title={
        s.tab === 'sessions'
          ? 'Sessões PPPoE'
          : PPPOE_TABS.find(([id]) => id === s.tab)?.[1] || 'Sessões PPPoE'
      }
      source="SSH"
      readStatus={
        s.tab === 'sessions' && !s.initialRead.elapsed
          ? s.pageRead
          : s.initialRead
      }
      age={<PPPReadingAge at={s.current?.provenance.ended_at} />}
      data={readingUpdateState(
        <PPPoETabContent
          s={s}
          refs={refs}
          disabled={disabled}
          openEquipment={openEquipment}
          onOpenSession={openSession}
          onFocusOrigin={rememberFocus}
        />,
        observationReadingStatus(s, disabled),
      )}
    />
  );
}
function initialSessionsSkeleton({ s, section }: WorkspaceProps) {
  if (section !== 'sessions' || s.tab !== 'sessions') return;
  const waitingForPage =
    s.current &&
    !s.hasCompletedPage &&
    ['idle', 'loading'].includes(s.pageState);
  if (!waitingForPage && !(s.loading && !s.current)) return;
  return (
    <DataBlock
      title="PPP"
      source="coletor"
      data={{ state: 'loading' }}
      readStatus={waitingForPage ? s.pageRead : s.initialRead}
    />
  );
}

function pppCatalogScreen(tab: PPPoETab) {
  if (
    tab === 'servers' ||
    tab === 'secrets' ||
    tab === 'profiles' ||
    tab === 'l2tp'
  )
    return tab;
}

export function PPPoEWorkspace(p: WorkspaceProps) {
  const { s, refs, section } = p;
  const catalog = usePPPCatalogRefresh({
    profile: s.profile,
    activation: s.activation,
    devices: [s.device],
    available: !p.disabled && !!s.device.fingerprint,
  });
  const catalogScreen = pppCatalogScreen(s.tab);
  const { focusedControlRef, detailIntentRef, detailTriggerRef, workspaceRef } =
    refs;
  const skeleton = initialSessionsSkeleton(p);
  if (p.embedded && skeleton) return skeleton;
  return (
    <section
      ref={workspaceRef}
      className="pppoe-workspace"
      onFocusCapture={(event) => {
        focusedControlRef.current = event.target as HTMLElement;
      }}
      onKeyDown={(event) => {
        if (event.key === 'Escape' && s.selected) {
          ++detailIntentRef.current;
          s.select(undefined);
          if (detailTriggerRef.current?.isConnected)
            detailTriggerRef.current.focus();
          event.preventDefault();
        }
      }}
      aria-label="Diagnóstico PPPoE"
      tabIndex={0}
    >
      <PPPoEHeader s={s} section={section} onTabChange={p.onTabChange} />
      {!skeleton && <PPPoEStatusBanners s={s} />}
      {s.tab === 'history' && (
        <PPPHistoryPanel
          profile={s.profile}
          activation={s.activation}
          device={s.device.id}
          devices={[s.device]}
          refresh={s.refresh}
          period={s.historyPeriod}
          onPeriodChange={s.setHistoryPeriod}
        />
      )}
      {catalogScreen && (
        <PPPCatalogPanel
          key={catalogScreen}
          profile={s.profile}
          activation={s.activation}
          device={s.device.id}
          screen={catalogScreen}
          openEquipment={p.openEquipment}
          refresh={catalog.refresh}
          onCatalogDates={catalog.setDates}
        />
      )}
      {!catalogScreen &&
        s.tab !== 'history' &&
        (skeleton || <ObservationBlock {...p} />)}
      {catalogScreen && catalog.error && <p role="alert">{catalog.error}</p>}
    </section>
  );
}
