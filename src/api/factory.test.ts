import assert from 'node:assert/strict';
import test from 'node:test';
import { createApiClient } from './factory.ts';
import { HttpApi } from './httpApi.ts';
import { MockApi } from './mockApi.ts';

test('createApiClient selects MockApi for the development default', () => {
  assert.ok(createApiClient() instanceof MockApi);
  assert.ok(createApiClient('mock') instanceof MockApi);
});

test('createApiClient can construct the HTTP API explicitly', () => {
  assert.ok(createApiClient('http', 'http://127.0.0.1:8080') instanceof HttpApi);
});
