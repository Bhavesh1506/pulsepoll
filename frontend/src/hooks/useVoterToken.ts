import { useMemo } from 'react';

const VOTER_TOKEN_KEY = 'pulsepoll_voter_token';

function generateUUIDv4(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  // RFC4122 v4 fallback for older browsers
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

export function getOrCreateVoterToken(): string {
  try {
    const existing = localStorage.getItem(VOTER_TOKEN_KEY);
    if (existing && existing.length >= 8) {
      return existing;
    }
    const created = generateUUIDv4();
    localStorage.setItem(VOTER_TOKEN_KEY, created);
    return created;
  } catch {
    return generateUUIDv4();
  }
}

export function useVoterToken(): string {
  return useMemo(() => getOrCreateVoterToken(), []);
}
