import {createRoot} from 'react-dom/client';
import type {ComponentType} from 'react';
import {QueryClientProvider} from '@tanstack/react-query';
import {queryClient} from './lib/queryClient';
import {Toaster} from './components/Toaster';
import {ErrorBoundary} from './components/ErrorBoundary';
import {PlanEditor} from './components/PlanEditor';
import type {PlanEditorProps} from './components/PlanEditor';
import {NotificationBell} from './components/NotificationBell';
import type {NotificationBellProps} from './components/NotificationBell';
import {PasswordInput} from './components/PasswordInput';
import type {PasswordInputProps} from './components/PasswordInput';
import {DashboardReadings} from './components/DashboardReadings';
import type {DashboardReadingsProps} from './components/DashboardReadings';

// Island name to props; the names match the @React calls in internal/views.
interface IslandProps {
  PlanEditor: PlanEditorProps;
  NotificationBell: NotificationBellProps;
  PasswordInput: PasswordInputProps;
  DashboardReadings: DashboardReadingsProps;
}

const islands: {
  [Name in keyof IslandProps]: ComponentType<IslandProps[Name]>;
} = {
  PlanEditor,
  NotificationBell,
  PasswordInput,
  DashboardReadings,
};

function isIslandName(name: string): name is keyof IslandProps {
  return Object.hasOwn(islands, name);
}

function parseProps(json: string | null): object {
  if (!json) return {};
  try {
    const props: unknown = JSON.parse(json);
    return typeof props === 'object' && props !== null ? props : {};
  } catch {
    return {};
  }
}

document.addEventListener('DOMContentLoaded', () => {
  const globalRoot = document.createElement('div');
  globalRoot.id = 'react-global-root';
  document.body.appendChild(globalRoot);
  createRoot(globalRoot).render(<Toaster />);

  document.querySelectorAll('[data-react-component]').forEach(mount => {
    const name = mount.getAttribute('data-react-component');
    if (!name) return;
    if (!isIslandName(name)) {
      console.warn(`React component '${name}' not found in registry.`);
      return;
    }
    // The server renders props from typed Go values for this island.
    const Island = islands[name] as ComponentType<object>;
    const props = parseProps(mount.getAttribute('data-props'));
    createRoot(mount).render(
      <QueryClientProvider client={queryClient}>
        <ErrorBoundary>
          <Island {...props} />
        </ErrorBoundary>
      </QueryClientProvider>,
    );
  });
});
