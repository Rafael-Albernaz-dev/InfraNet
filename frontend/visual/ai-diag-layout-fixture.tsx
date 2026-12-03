import { Desktop } from '../src/app/desktop';
import { ConsoleWorkspace } from '../src/app/console-workspace';
import { AIDiagPage } from '../src/features/aidiag/ai-diag-page';
import {
  clearCachedAIJobs,
  setCachedAIJob,
} from '../src/features/aidiag/ai-diag-state';
import { FIXTURE_JOB, RUNNING_JOB } from './ai-diag-layout-data';

const noop = () => {};

function sceneScope(scene: string): string {
  if (scene === 'ia-da-ficha') return 'AP-NORTE';
  if (scene === 'ia-de-eventos') return 'eventos';
  return '';
}

export function AIDiagLayoutScene({
  scene,
  theme,
}: {
  scene: string;
  theme: string;
}) {
  clearCachedAIJobs();
  if (scene === 'ia-resposta' || scene === 'ia-andamento') {
    setCachedAIJob(
      'visual|fixture',
      scene === 'ia-andamento' ? RUNNING_JOB : FIXTURE_JOB,
    );
  }
  return (
    <ConsoleWorkspace
      scope={{ profile: 'visual', activation: 'fixture' }}
      theme={theme}
      selected=""
    >
      <Desktop
        page={scene === 'ia-config' ? 'settings' : 'ai'}
        settingsTab={scene === 'ia-config' ? 'ia' : undefined}
        navigate={noop}
        brand={{ name: 'Empresa-0001', accent: 'teal', logo: '' }}
        account="Administrador"
        theme={theme}
        setTheme={noop}
        connected
        busy={false}
        companies={[
          { id: 'visual', name: 'Empresa-0001', count: 5 },
          { id: 'other', name: 'Empresa-0002', count: 0 },
        ]}
        activeProfile="visual"
        create={noop}
        enter={noop}
        logout={noop}
        unavailable={noop}
        security={noop}
        changePassword={async () => true}
        ai={
          <AIDiagPage
            profile="visual"
            activation="fixture"
            scope={sceneScope(scene)}
            onClearScope={noop}
            onOpenEvents={noop}
            onConfigure={noop}
          />
        }
      />
    </ConsoleWorkspace>
  );
}
