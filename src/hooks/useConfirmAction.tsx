import React, { useCallback, useRef, useState } from 'react';
import { ConfirmModal } from '../components/ConfirmModal.tsx';

type ConfirmationOptions = {
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  isDestructive?: boolean;
};

export function useConfirmAction() {
  const [pending, setPending] = useState<ConfirmationOptions | null>(null);
  const resolveRef = useRef<((confirmed: boolean) => void) | null>(null);

  const confirm = useCallback((options: ConfirmationOptions): Promise<boolean> => {
    if (resolveRef.current) resolveRef.current(false);
    return new Promise((resolve) => {
      resolveRef.current = resolve;
      setPending(options);
    });
  }, []);

  const finish = useCallback((confirmed: boolean) => {
    const resolve = resolveRef.current;
    resolveRef.current = null;
    setPending(null);
    resolve?.(confirmed);
  }, []);

  const dialog = (
    <ConfirmModal
      isOpen={pending !== null}
      title={pending?.title ?? ''}
      message={pending?.message ?? ''}
      confirmLabel={pending?.confirmLabel}
      cancelLabel={pending?.cancelLabel}
      isDestructive={pending?.isDestructive}
      onConfirm={() => finish(true)}
      onCancel={() => finish(false)}
    />
  );

  return { confirm, dialog };
}
