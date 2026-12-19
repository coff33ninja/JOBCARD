import { ApiClient } from './client.ts';
import { MockApi } from './mockApi.ts';
import { HttpApi } from './httpApi.ts';
import rawSeedData from '../../seed/seed.json';
import { RawSeedData } from './seedLoader.ts';

let clientInstance: ApiClient | null = null;

export function createApiClient(mode?: 'mock' | 'http', apiUrl?: string): ApiClient {
  const buildMode = import.meta.env?.VITE_API;

  // The desktop build is always backed by the local Go API. Keeping this as a
  // compile-time branch lets Vite remove MockApi and the sample seed payload
  // from the shipped desktop bundle instead of merely leaving them unused.
  if (buildMode === 'http') {
    if (mode === 'mock') {
      throw new Error('MockApi is unavailable in the desktop build');
    }
    const selectedUrl = apiUrl || import.meta.env?.VITE_API_URL || '';
    const selectedToken = import.meta.env?.VITE_API_TOKEN || '';
    return new HttpApi(selectedUrl, selectedToken);
  }

  const selectedMode = mode || buildMode || 'mock';
  const selectedUrl = apiUrl || import.meta.env?.VITE_API_URL || '';
  if (selectedMode === 'http') {
    const selectedToken = import.meta.env?.VITE_API_TOKEN || '';
    return new HttpApi(selectedUrl, selectedToken);
  }

  return new MockApi(rawSeedData as unknown as RawSeedData);
}

export function getApiClient(): ApiClient {
  if (!clientInstance) {
    clientInstance = createApiClient();
  }
  return clientInstance;
}

export function resetApiClient(): void {
  clientInstance = null;
}
