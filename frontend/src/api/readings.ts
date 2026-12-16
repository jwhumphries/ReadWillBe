import {useMutation, useQueryClient} from '@tanstack/react-query';
import {api} from './client';

export interface CompleteReadingCallbacks {
  onSuccess: (readingId: number) => void;
  onError: () => void;
}

export function useCompleteReading({
  onSuccess,
  onError,
}: CompleteReadingCallbacks) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (readingId: number) => {
      await api.post(`/reading/${readingId}/complete`);
      return readingId;
    },
    onSuccess: readingId => {
      onSuccess(readingId);
      void queryClient.invalidateQueries({queryKey: ['notifications']});
    },
    onError,
  });
}
