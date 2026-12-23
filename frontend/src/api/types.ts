export type PollStatus = 'open' | 'closed';

export interface User {
  id: string;
  name: string;
  email: string;
  created_at: string;
}

export interface AuthResponse {
  token: string;
  user: User;
}

export interface PollOption {
  id: string;
  text: string;
  votes?: number;
}

export interface Poll {
  id: string;
  slug: string;
  creator_id: string;
  question: string;
  options: PollOption[];
  status: PollStatus;
  show_results_before_vote: boolean;
  results_hidden: boolean;
  total_votes: number;
  live_viewers: number;
  expires_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface PublicPollResponse {
  poll: Poll;
  live_viewers: number;
  has_voted: boolean;
  voted_option_id?: string;
  is_creator: boolean;
}

export interface VoteResponse {
  poll: Poll;
  voted_option_id: string;
}

export interface CreatePollInput {
  question: string;
  options: string[];
  expires_at?: string;
  show_results_before_vote: boolean;
}

export interface ApiErrorPayload {
  error?: {
    code?: string;
    message?: string;
    details?: Record<string, string>;
  };
}

export interface WSOptionCount {
  id: string;
  text?: string;
  votes?: number;
}

export type WSEventType =
  | 'snapshot'
  | 'vote_update'
  | 'presence_update'
  | 'status_update'
  | 'poll_deleted';

export interface WSMessage {
  type: WSEventType;
  poll_id: string;
  status?: PollStatus;
  expires_at?: string | null;
  total_votes?: number;
  live_viewers?: number;
  results_hidden?: boolean;
  options?: WSOptionCount[];
}
