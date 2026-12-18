import React, { useCallback, useRef, useState } from 'react';
import { PromptFormModal, PromptFormOptions } from '../components/PromptFormModal.tsx';

export function usePromptForm() {
  const [pending, setPending] = useState<PromptFormOptions | null>(null);
  const resolveRef = useRef<((values: string[] | null) => void) | null>(null);

  const prompt = useCallback((options: PromptFormOptions): Promise<string[] | null> => {
    if (resolveRef.current) resolveRef.current(null);
    return new Promise((resolve) => {
      resolveRef.current = resolve;
      setPending(options);
    });
  }, []);

  const finish = useCallback((values: string[] | null) => {
    const resolve = resolveRef.current;
    resolveRef.current = null;
    setPending(null);
    resolve?.(values);
  }, []);

  const dialog = (
    <PromptFormModal
      options={pending}
      onSubmit={(values) => finish(values)}
      onCancel={() => finish(null)}
    />
  );

  return { prompt, dialog };
}
