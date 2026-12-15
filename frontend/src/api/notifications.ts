import {useQuery} from '@tanstack/react-query';
import {api} from './client';
import type {NotificationCount, NotificationReadings} from './types';

export function useNotificationCount(
  initialCount: number,
  pollInterval: number,
) {
  return useQuery({
    queryKey: ['notifications', 'count'],
    queryFn: () => api.get<NotificationCount>('/api/notifications/count'),
    initialData: {count: initialCount},
    refetchInterval: pollInterval,
  });
}

// Fetched on demand, when the dropdown opens.
export function useNotificationReadings() {
  return useQuery({
    queryKey: ['notifications', 'readings'],
    queryFn: () => api.get<NotificationReadings>('/api/notifications/readings'),
    enabled: false,
  });
}
