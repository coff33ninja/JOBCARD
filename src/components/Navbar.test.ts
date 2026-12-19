import assert from 'node:assert/strict';
import { test } from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { Navbar } from './Navbar.tsx';

test('navigation disclosures expose their expanded state and controlled panels', () => {
  const markup = renderToStaticMarkup(
    React.createElement(Navbar, {
      activeTab: 'dashboard',
      onNavigate: () => undefined,
      onNewDoc: () => undefined,
    }),
  );

  assert.match(markup, /aria-label="Toggle navigation" aria-expanded="false" aria-controls="mobile-navigation-menu"/);
  assert.match(markup, /<nav id="mobile-navigation-menu" aria-label="Mobile navigation" hidden=""/);
  assert.match(markup, /aria-expanded="false" aria-controls="new-document-menu"/);
  assert.match(markup, /id="new-document-menu" role="group" aria-label="Document creation options" hidden=""/);
});
