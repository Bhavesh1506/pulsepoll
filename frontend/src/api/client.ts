import type { ApiErrorPayload } from './types';

export const TOKEN_STORAGE_KEY = 'pulsepoll_token';
export const UNAUTHORIZED_EVENT = 'pulsepoll:unauthorized';

const rawApiUrl = import.meta.env.VITE_API_URL || 'http://localhost:8080';
export const API_BASE_URL = rawApiUrl.replace(/\/+$/, '');

export function getWebSocketBaseUrl(): string {
  const explicitWs = import.meta.env.VITE_WS_URL?.trim();
  if (explicitWs) {
    return explicitWs.replace(/\/+$/, '');
  }
  if (API_BASE_URL.startsWith('https://')) {
    return 'wss://' + API_BASE_URL.slice('https://'.length);
  }
  if (API_BASE_URL.startsWith('http://')) {
    return 'ws://' + API_BASE_URL.slice('http://'.length);
  }
  // Fallback for relative paths
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}${API_BASE_URL.startsWith('/') ? API_BASE_URL : `/${API_BASE_URL}`}`;
}

export class ApiError extends Error {
  public readonly status: number;
  public readonly code: string;
  public readonly details?: Record<string, string>;

  constructor(status: number, code: string, message: string, details?: Record<string, string>) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export interface RequestOptions extends Omit<RequestInit, 'headers'> {
  headers?: Record<string, string>;
  voterToken?: string;
  skipAuth?: boolean;
  emitUnauthorized?: boolean;
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const {
    headers = {},
    voterToken,
    skipAuth = false,
    emitUnauthorized = true,
    body,
    ...rest
  } = options;

  const finalHeaders: Record<string, string> = {
    Accept: 'application/json',
    ...headers,
  };

  if (body !== undefined && !(body instanceof FormData)) {
    finalHeaders['Content-Type'] = 'application/json';
  }

  if (!skipAuth) {
    const token = localStorage.getItem(TOKEN_STORAGE_KEY);
    if (token) {
      finalHeaders['Authorization'] = `Bearer ${token}`;
    }
  }

  if (voterToken) {
    finalHeaders['X-Voter-Token'] = voterToken;
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      ...rest,
      headers: finalHeaders,
      body,
    });
  } catch {
    throw new ApiError(
      0,
      'NETWORK_ERROR',
      'Unable to reach the server. Please check your connection and try again.'
    );
  }

  const contentType = response.headers.get('content-type') || '';
  const isJson = contentType.includes('application/json');
  const data = isJson ? await response.json().catch(() => null) : null;

  if (!response.ok) {
    const errPayload = data as ApiErrorPayload | null;
    const code = errPayload?.error?.code || `HTTP_${response.status}`;
    const message =
      errPayload?.error?.message ||
      (response.status === 429
        ? 'Too many requests. Please wait a moment and try again.'
        : 'Something went wrong. Please try again.');
    const details = errPayload?.error?.details;

    if (response.status === 401 && emitUnauthorized && !skipAuth) {
      localStorage.removeItem(TOKEN_STORAGE_KEY);
      window.dispatchEvent(new CustomEvent(UNAUTHORIZED_EVENT));
    }

    throw new ApiError(response.status, code, message, details);
  }

  return data as T;
}
