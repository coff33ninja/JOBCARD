import { useEffect, useRef } from 'react';

const FOCUSABLE_SELECTOR = [
  'button:not([disabled])',
  'a[href]',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(',');

/**
 * Gives a rendered modal dialog initial focus, an Escape-to-close path,
 * a contained Tab sequence, and focus restoration to its opener.
 */
export function useAccessibleDialog<T extends HTMLElement>(
  isOpen: boolean,
  onClose: () => void,
  isBusy = false,
) {
  const dialogRef = useRef<T | null>(null);
  const closeRef = useRef(onClose);
  const busyRef = useRef(isBusy);

  useEffect(() => {
    closeRef.current = onClose;
    busyRef.current = isBusy;
  }, [onClose, isBusy]);

  useEffect(() => {
    if (!isOpen) return;

    const previouslyFocused = document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;

    const getFocusable = (): HTMLElement[] => {
      const dialog = dialogRef.current;
      if (!dialog) return [];
      return Array.from(dialog.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR))
        .filter((element) =>
          element.getClientRects().length > 0 &&
          getComputedStyle(element).visibility !== 'hidden' &&
          element.getAttribute('aria-hidden') !== 'true'
        );
    };

    const focusFirst = () => {
      const preferredCandidate = dialogRef.current?.querySelector<HTMLElement>(
        'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])'
      );
      const preferred = preferredCandidate &&
        preferredCandidate.getClientRects().length > 0 &&
        getComputedStyle(preferredCandidate).visibility !== 'hidden'
        ? preferredCandidate
        : undefined;
      const first = preferred ?? getFocusable()[0];
      (first ?? dialogRef.current)?.focus();
    };

    focusFirst();

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        if (!busyRef.current) closeRef.current();
        return;
      }

      if (event.key !== 'Tab') return;

      const focusable = getFocusable();
      const dialog = dialogRef.current;
      if (focusable.length === 0) {
        event.preventDefault();
        dialog?.focus();
        return;
      }

      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      const active = document.activeElement;

      if (event.shiftKey && (active === first || !dialog?.contains(active))) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && (active === last || !dialog?.contains(active))) {
        event.preventDefault();
        first.focus();
      }
    };

    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('keydown', handleKeyDown);
      if (previouslyFocused?.isConnected) previouslyFocused.focus();
    };
  }, [isOpen]);

  return dialogRef;
}
