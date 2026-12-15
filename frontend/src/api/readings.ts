import {useMutation, useQueryClient} from '@tanstack/react-query';
import {api} from './client';

export function useCompleteReading() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (readingId: number) => {
      await api.post(`/reading/${readingId}/complete`);
      return readingId;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({queryKey: ['notifications']});
    },
  });
}
