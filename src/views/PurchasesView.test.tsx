import React from 'react';
import { strict as assert } from 'node:assert';
import test from 'node:test';
import { renderToStaticMarkup } from 'react-dom/server';
import { PurchasesView } from './PurchasesView.tsx';

test('PurchasesView renders the purchase register and primary workflow entry points', () => {
  const html = renderToStaticMarkup(React.createElement(PurchasesView));
  assert.match(html, /Purchase orders/);
  assert.match(html, /Purchase register/);
  assert.match(html, /New purchase/);
  assert.match(html, /Loading purchases/);
});
