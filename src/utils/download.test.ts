import test from 'node:test';
import assert from 'node:assert/strict';
import { downloadBlob, OBJECT_URL_REVOKE_DELAY_MS } from './download.ts';

test('downloadBlob defers object URL revocation until after the download starts', () => {
  const originalDocument = Object.getOwnPropertyDescriptor(globalThis, 'document');
  const originalWindow = Object.getOwnPropertyDescriptor(globalThis, 'window');
  const originalCreate = URL.createObjectURL;
  const originalRevoke = URL.revokeObjectURL;

  let clicked = false;
  let removed = false;
  let appended = false;
  let scheduledDelay = 0;
  let scheduledCallback: (() => void) | undefined;
  const revoked: string[] = [];
  const anchor = {
    href: '',
    download: '',
    style: {} as CSSStyleDeclaration,
    click: () => { clicked = true; },
    remove: () => { removed = true; },
  };

  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: {
      createElement: () => anchor,
      body: { appendChild: () => { appended = true; } },
    } as unknown as Document,
  });
  Object.defineProperty(globalThis, 'window', {
    configurable: true,
    value: {
      setTimeout: (callback: () => void, delay: number) => {
        scheduledCallback = callback;
        scheduledDelay = delay;
        return 1;
      },
    } as unknown as Window,
  });
  URL.createObjectURL = () => 'blob:jobcard-test';
  URL.revokeObjectURL = (url: string) => { revoked.push(url); };

  try {
    downloadBlob(new Blob(['test']), 'invoice.docx');

    assert.equal(anchor.href, 'blob:jobcard-test');
    assert.equal(anchor.download, 'invoice.docx');
    assert.equal(appended, true);
    assert.equal(clicked, true);
    assert.equal(removed, true);
    assert.deepEqual(revoked, []);
    assert.equal(scheduledDelay, OBJECT_URL_REVOKE_DELAY_MS);
    assert.ok(scheduledCallback);

    scheduledCallback();
    assert.deepEqual(revoked, ['blob:jobcard-test']);
  } finally {
    URL.createObjectURL = originalCreate;
    URL.revokeObjectURL = originalRevoke;
    if (originalDocument) Object.defineProperty(globalThis, 'document', originalDocument);
    else Reflect.deleteProperty(globalThis, 'document');
    if (originalWindow) Object.defineProperty(globalThis, 'window', originalWindow);
    else Reflect.deleteProperty(globalThis, 'window');
  }
});
