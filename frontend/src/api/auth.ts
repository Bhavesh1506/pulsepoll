import { apiRequest } from './client';
import type { AuthResponse, User } from './types';

export const authApi = {
  signup(input: { name: string; email: string; password: string }): Promise<AuthResponse> {
    return apiRequest<AuthResponse>('/api/auth/signup', {
      method: 'POST',
      body: JSON.stringify(input),
      skipAuth: true,
      emitUnauthorized: false,
    });
  },

  login(input: { email: string; password: string }): Promise<AuthResponse> {
    return apiRequest<AuthResponse>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify(input),
      skipAuth: true,
      emitUnauthorized: false,
    });
  },

  me(): Promise<{ user: User }> {
    return apiRequest<{ user: User }>('/api/auth/me', {
      method: 'GET',
    });
  },
};
