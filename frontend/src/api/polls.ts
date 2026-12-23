import { apiRequest } from './client';
import type {
  CreatePollInput,
  Poll,
  PollStatus,
  PublicPollResponse,
  VoteResponse,
} from './types';

export const pollsApi = {
  create(input: CreatePollInput): Promise<{ poll: Poll }> {
    return apiRequest<{ poll: Poll }>('/api/polls', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },

  listMine(): Promise<{ polls: Poll[] }> {
    return apiRequest<{ polls: Poll[] }>('/api/polls', {
      method: 'GET',
    });
  },

  updateStatus(id: string, status: PollStatus): Promise<{ poll: Poll }> {
    return apiRequest<{ poll: Poll }>(`/api/polls/${encodeURIComponent(id)}/status`, {
      method: 'PATCH',
      body: JSON.stringify({ status }),
    });
  },

  delete(id: string): Promise<{ deleted: boolean }> {
    return apiRequest<{ deleted: boolean }>(`/api/polls/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  getPublicBySlug(slug: string, voterToken?: string): Promise<PublicPollResponse> {
    return apiRequest<PublicPollResponse>(`/api/polls/slug/${encodeURIComponent(slug)}`, {
      method: 'GET',
      voterToken,
      emitUnauthorized: false,
    });
  },

  castVote(slug: string, optionId: string, voterToken: string): Promise<VoteResponse> {
    return apiRequest<VoteResponse>(`/api/polls/slug/${encodeURIComponent(slug)}/vote`, {
      method: 'POST',
      body: JSON.stringify({ option_id: optionId }),
      voterToken,
      skipAuth: true,
      emitUnauthorized: false,
    });
  },
};
