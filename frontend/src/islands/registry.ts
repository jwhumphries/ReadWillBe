import type {ReactNode} from 'react';
import type {DashboardReadingsProps} from '../components/DashboardReadings';
import type {NotificationBellProps} from '../components/NotificationBell';
import type {PasswordInputProps} from '../components/PasswordInput';
import type {PlanEditorProps} from '../components/PlanEditor';

// Island name to props. Each name matches a typed constructor in
// internal/views/island.go.
export interface IslandProps {
  DashboardReadings: DashboardReadingsProps;
  NotificationBell: NotificationBellProps;
  PasswordInput: PasswordInputProps;
  PlanEditor: PlanEditorProps;
}

export type IslandRegistry = {
  [Name in keyof IslandProps]: () => Promise<
    (props: IslandProps[Name]) => ReactNode
  >;
};

// One lazy chunk per island.
export const islands: IslandRegistry = {
  DashboardReadings: () =>
    import('../components/DashboardReadings').then(m => m.DashboardReadings),
  NotificationBell: () =>
    import('../components/NotificationBell').then(m => m.NotificationBell),
  PasswordInput: () =>
    import('../components/PasswordInput').then(m => m.PasswordInput),
  PlanEditor: () => import('../components/PlanEditor').then(m => m.PlanEditor),
};
