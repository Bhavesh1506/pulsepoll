import { useCallback, useEffect, useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import {
  AlertTriangle,
  BarChart2,
  CheckCircle2,
  Clock,
  EyeOff,
  Loader2,
  Lock,
  Play,
  QrCode,
  Users,
} from 'lucide-react';
import { pollsApi } from '../api/polls';
import { ApiError } from '../api/client';
import type { Poll, WSMessage } from '../api/types';
import { useAuth } from '../context/AuthContext';
import { useToast } from '../context/ToastContext';
import { useVoterToken } from '../hooks/useVoterToken';
import { usePollWebSocket } from '../hooks/usePollWebSocket';
import { ResultBars } from '../components/ResultBars';
import { ShareModal } from '../components/ShareModal';
import { LivePollSkeleton } from '../components/Skeletons';

export function LivePollPage() {
  const { slug } = useParams<{ slug: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const { token: authToken } = useAuth();
  const voterToken = useVoterToken();
  const { success, error: toastError, info } = useToast();

  const [poll, setPoll] = useState<Poll | null>(null);
  const [liveViewers, setLiveViewers] = useState<number>(0);
  const [hasVoted, setHasVoted] = useState(false);
  const [votedOptionId, setVotedOptionId] = useState<string | undefined>(undefined);
  const [isCreator, setIsCreator] = useState(false);

  const [selectedOptionId, setSelectedOptionId] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [isNotFound, setIsNotFound] = useState(false);
  const [isDeleted, setIsDeleted] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [isVoting, setIsVoting] = useState(false);
  const [isUpdatingStatus, setIsUpdatingStatus] = useState(false);
  const [isShareOpen, setIsShareOpen] = useState(false);

  const fetchPoll = useCallback(async () => {
    if (!slug) return;
    setLoadError('');
    try {
      const res = await pollsApi.getPublicBySlug(slug, voterToken);
      setPoll(res.poll);
      setLiveViewers(res.live_viewers);
      setHasVoted(res.has_voted);
      setVotedOptionId(res.voted_option_id);
      setIsCreator(res.is_creator);
      setIsNotFound(false);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setIsNotFound(true);
      } else {
        setLoadError(err instanceof ApiError ? err.message : 'Unable to load this poll.');
      }
    } finally {
      setIsLoading(false);
    }
  }, [slug, voterToken]);

  useEffect(() => {
    setIsLoading(true);
    setIsNotFound(false);
    setIsDeleted(false);
    fetchPoll();
  }, [fetchPoll]);

  // Open ShareModal automatically when redirected from CreatePollPage (?share=1)
  useEffect(() => {
    if (poll && searchParams.get('share') === '1') {
      setIsShareOpen(true);
      const next = new URLSearchParams(searchParams);
      next.delete('share');
      setSearchParams(next, { replace: true });
    }
  }, [poll, searchParams, setSearchParams]);

  const handleWSMessage = useCallback(
    (msg: WSMessage) => {
      if (msg.type === 'poll_deleted') {
        setIsDeleted(true);
        info('This poll was deleted by its creator.');
        return;
      }

      if (msg.type === 'presence_update' && typeof msg.live_viewers === 'number') {
        setLiveViewers(msg.live_viewers);
        setPoll((prev) => (prev ? { ...prev, live_viewers: msg.live_viewers! } : prev));
        return;
      }

      if (msg.type === 'snapshot') {
        if (typeof msg.live_viewers === 'number') {
          setLiveViewers(msg.live_viewers);
        }
        setPoll((prev) => {
          if (!prev) return prev;
          const countsMap = new Map<string, number>();
          msg.options?.forEach((o) => {
            if (typeof o.votes === 'number') countsMap.set(o.id, o.votes);
          });
          const nextHidden = typeof msg.results_hidden === 'boolean' ? msg.results_hidden : prev.results_hidden;
          return {
            ...prev,
            status: msg.status ?? prev.status,
            expires_at: msg.expires_at !== undefined ? msg.expires_at : prev.expires_at,
            total_votes: msg.total_votes ?? prev.total_votes,
            live_viewers: msg.live_viewers ?? prev.live_viewers,
            results_hidden: nextHidden,
            options: prev.options.map((opt) =>
              countsMap.has(opt.id) ? { ...opt, votes: countsMap.get(opt.id) } : opt
            ),
          };
        });
        return;
      }

      if (msg.type === 'vote_update') {
        setPoll((prev) => {
          if (!prev) return prev;
          const countsMap = new Map<string, number>();
          msg.options?.forEach((o) => {
            if (typeof o.votes === 'number') countsMap.set(o.id, o.votes);
          });
          const nextHidden = typeof msg.results_hidden === 'boolean' ? msg.results_hidden : prev.results_hidden;
          return {
            ...prev,
            total_votes: msg.total_votes ?? prev.total_votes,
            results_hidden: nextHidden,
            options: prev.options.map((opt) =>
              countsMap.has(opt.id) ? { ...opt, votes: countsMap.get(opt.id) } : opt
            ),
          };
        });
        return;
      }

      if (msg.type === 'status_update') {
        setPoll((prev) => {
          if (!prev) return prev;
          const countsMap = new Map<string, number>();
          msg.options?.forEach((o) => {
            if (typeof o.votes === 'number') countsMap.set(o.id, o.votes);
          });
          const nextStatus = msg.status ?? prev.status;
          const nextHidden =
            typeof msg.results_hidden === 'boolean'
              ? msg.results_hidden
              : nextStatus === 'closed'
                ? false
                : prev.results_hidden;
          return {
            ...prev,
            status: nextStatus,
            total_votes: msg.total_votes ?? prev.total_votes,
            results_hidden: nextHidden,
            options:
              countsMap.size > 0
                ? prev.options.map((opt) =>
                    countsMap.has(opt.id) ? { ...opt, votes: countsMap.get(opt.id) } : opt
                  )
                : prev.options,
          };
        });
        if (msg.status === 'closed') {
          info('This poll has been closed.');
        } else if (msg.status === 'open') {
          info('This poll has been reopened.');
        }
      }
    },
    [info]
  );

  const wsState = usePollWebSocket({
    slug,
    voterToken,
    authToken,
    enabled: Boolean(poll) && !isNotFound && !isDeleted,
    onMessage: handleWSMessage,
    onReconnect: fetchPoll,
  });

  const handleVote = async (optionId: string) => {
    if (!slug || !poll || isVoting || hasVoted || poll.status === 'closed' || isDeleted) return;
    setSelectedOptionId(optionId);
    setIsVoting(true);
    try {
      const res = await pollsApi.castVote(slug, optionId, voterToken);
      setPoll(res.poll);
      setHasVoted(true);
      setVotedOptionId(res.voted_option_id);
      success('Vote recorded!');
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 409 && err.code === 'ALREADY_VOTED') {
          toastError('You have already voted on this poll.');
          await fetchPoll();
        } else if (err.status === 409 && err.code === 'POLL_CLOSED') {
          toastError('This poll is now closed.');
          await fetchPoll();
        } else if (err.status === 429) {
          toastError('Too many vote attempts. Please wait a moment and try again.');
        } else {
          toastError(err.message);
        }
      } else {
        toastError('Could not submit your vote. Please try again.');
      }
      setSelectedOptionId(null);
    } finally {
      setIsVoting(false);
    }
  };

  const handleToggleStatus = async () => {
    if (!poll || !isCreator || isUpdatingStatus) return;
    const nextStatus = poll.status === 'open' ? 'closed' : 'open';
    setIsUpdatingStatus(true);
    try {
      const res = await pollsApi.updateStatus(poll.id, nextStatus);
      setPoll(res.poll);
      success(nextStatus === 'closed' ? 'Poll closed.' : 'Poll reopened.');
    } catch (err) {
      toastError(err instanceof ApiError ? err.message : 'Failed to update status.');
    } finally {
      setIsUpdatingStatus(false);
    }
  };

  if (isLoading) {
    return <LivePollSkeleton />;
  }

  if (isNotFound) {
    return (
      <main className="mx-auto flex max-w-md flex-col items-center px-4 py-24 text-center">
        <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-100 text-slate-500">
          <BarChart2 className="h-6 w-6" />
        </div>
        <h1 className="mt-5 text-2xl font-bold text-slate-900">Poll not found</h1>
        <p className="mt-2 text-sm text-slate-500">
          This poll link may be incorrect, or the poll has been removed.
        </p>
        <Link
          to="/"
          className="mt-6 rounded-xl bg-slate-900 px-5 py-2.5 text-sm font-semibold text-white transition hover:bg-slate-800"
        >
          Back to home
        </Link>
      </main>
    );
  }

  if (loadError || !poll) {
    return (
      <main className="mx-auto flex max-w-md flex-col items-center px-4 py-24 text-center">
        <p className="text-sm font-medium text-rose-600">{loadError || 'Something went wrong.'}</p>
        <button
          type="button"
          onClick={fetchPoll}
          className="mt-4 rounded-xl bg-slate-900 px-5 py-2.5 text-sm font-semibold text-white transition hover:bg-slate-800"
        >
          Retry
        </button>
      </main>
    );
  }

  const isClosed = poll.status === 'closed';
  const showResults = hasVoted || !poll.results_hidden || isClosed || isCreator;
  const canVote = !isClosed && !hasVoted && !isDeleted;

  return (
    <main className="mx-auto max-w-2xl px-4 py-8 sm:px-6 sm:py-14">
      {/* Deleted banner */}
      {isDeleted && (
        <div className="mb-5 flex items-center justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          <div className="flex items-center gap-2.5">
            <AlertTriangle className="h-4 w-4 shrink-0" />
            <span className="font-medium">This poll has been deleted by its creator.</span>
          </div>
          <Link to="/" className="shrink-0 font-semibold underline underline-offset-2">
            Home
          </Link>
        </div>
      )}

      {/* Creator toolbar */}
      {isCreator && !isDeleted && (
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white px-4 py-2.5 shadow-sm">
          <span className="text-xs font-medium text-slate-500">Creator controls</span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setIsShareOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
            >
              <QrCode className="h-3.5 w-3.5" />
              Share / QR
            </button>
            <button
              type="button"
              disabled={isUpdatingStatus}
              onClick={handleToggleStatus}
              className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3 py-1.5 text-xs font-medium text-white transition hover:bg-slate-800 disabled:opacity-50"
            >
              {isClosed ? <Play className="h-3.5 w-3.5" /> : <Lock className="h-3.5 w-3.5" />}
              {isClosed ? 'Reopen poll' : 'Close poll'}
            </button>
          </div>
        </div>
      )}

      {/* Main Poll Card */}
      <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-8">
        {/* Status & live metadata bar */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <span
              className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold ring-1 ring-inset ${
                isClosed
                  ? 'bg-slate-100 text-slate-600 ring-slate-200'
                  : 'bg-emerald-50 text-emerald-700 ring-emerald-200'
              }`}
            >
              {!isClosed && <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-500" />}
              {isClosed ? 'Closed' : 'Live'}
            </span>

            {!isDeleted && (
              <span
                className="inline-flex items-center gap-1.5 text-xs text-slate-400"
                title={wsState === 'live' ? 'Real-time updates active' : 'Reconnecting to live stream'}
              >
                <span
                  className={`h-1.5 w-1.5 rounded-full ${
                    wsState === 'live'
                      ? 'bg-emerald-500'
                      : wsState === 'reconnecting' || wsState === 'connecting'
                        ? 'animate-pulse bg-amber-500'
                        : 'bg-slate-300'
                  }`}
                />
                {wsState === 'live'
                  ? 'Live sync'
                  : wsState === 'reconnecting'
                    ? 'Reconnecting...'
                    : wsState === 'connecting'
                      ? 'Connecting...'
                      : 'Offline'}
              </span>
            )}
          </div>

          <div className="flex items-center gap-3 text-xs font-medium text-slate-500 tabular-nums">
            <span className="inline-flex items-center gap-1.5 rounded-full bg-slate-50 px-2.5 py-1 ring-1 ring-inset ring-slate-200/80">
              <Users className="h-3.5 w-3.5 text-slate-400" />
              {liveViewers} watching
            </span>
            <span className="inline-flex items-center gap-1.5">
              <BarChart2 className="h-3.5 w-3.5 text-slate-400" />
              {poll.total_votes.toLocaleString()} {poll.total_votes === 1 ? 'vote' : 'votes'}
            </span>
          </div>
        </div>

        {/* Question */}
        <h1 className="mt-6 text-xl font-bold leading-snug tracking-tight text-slate-900 sm:text-2xl">
          {poll.question}
        </h1>

        {poll.expires_at && (
          <p className="mt-2 inline-flex items-center gap-1.5 text-xs text-slate-400">
            <Clock className="h-3.5 w-3.5" />
            {isClosed ? 'Ended ' : 'Closes '}
            {new Date(poll.expires_at).toLocaleString(undefined, {
              month: 'short',
              day: 'numeric',
              hour: 'numeric',
              minute: '2-digit',
            })}
          </p>
        )}

        {/* Voting options (when viewer can vote) */}
        {canVote && (
          <div className="mt-7 space-y-2.5">
            {poll.options.map((opt) => {
              const isSelected = selectedOptionId === opt.id;
              return (
                <button
                  key={opt.id}
                  type="button"
                  disabled={isVoting}
                  onClick={() => handleVote(opt.id)}
                  className={`group flex w-full items-center justify-between gap-4 rounded-xl border px-4 py-3.5 text-left text-sm font-medium transition sm:text-base ${
                    isSelected
                      ? 'border-indigo-500 bg-indigo-50 text-indigo-900 ring-1 ring-indigo-500'
                      : 'border-slate-200 bg-white text-slate-800 hover:border-indigo-300 hover:bg-indigo-50/40 active:scale-[0.99]'
                  } disabled:cursor-not-allowed disabled:opacity-70`}
                >
                  <span>{opt.text}</span>
                  <span className="shrink-0">
                    {isVoting && isSelected ? (
                      <Loader2 className="h-4 w-4 animate-spin text-indigo-600" />
                    ) : (
                      <span className="block h-4 w-4 rounded-full border-2 border-slate-300 transition group-hover:border-indigo-500" />
                    )}
                  </span>
                </button>
              );
            })}
          </div>
        )}

        {/* Feedback note after voting or when closed */}
        {hasVoted && !isClosed && (
          <div className="mt-6 flex items-center gap-2 rounded-xl bg-emerald-50 px-3.5 py-2.5 text-xs font-medium text-emerald-800 ring-1 ring-inset ring-emerald-200/70">
            <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
            Thanks for voting! Live results update automatically below.
          </div>
        )}

        {/* Hidden results notice */}
        {!showResults && (
          <div className="mt-6 flex items-center gap-2.5 rounded-xl border border-dashed border-slate-200 bg-slate-50 px-4 py-3 text-xs text-slate-600">
            <EyeOff className="h-4 w-4 shrink-0 text-slate-400" />
            <span>
              Results unlock as soon as you cast your vote.{' '}
              <strong className="font-semibold text-slate-800 tabular-nums">
                {poll.total_votes.toLocaleString()}
              </strong>{' '}
              {poll.total_votes === 1 ? 'response' : 'responses'} recorded so far.
            </span>
          </div>
        )}

        {/* Live Animated Result Bars */}
        {showResults && (
          <div className={canVote ? 'mt-7 border-t border-slate-100 pt-6' : 'mt-6'}>
            {canVote && (
              <p className="mb-3 text-xs font-semibold uppercase tracking-wider text-slate-400">
                Live results
              </p>
            )}
            <ResultBars
              options={poll.options}
              totalVotes={poll.total_votes}
              votedOptionId={votedOptionId}
            />
          </div>
        )}

        {/* Footer */}
        <div className="mt-8 flex items-center justify-between border-t border-slate-100 pt-4 text-xs text-slate-400">
          <span>
            Code: <strong className="font-mono font-semibold text-slate-600">{poll.slug}</strong>
          </span>
          <button
            type="button"
            onClick={() => setIsShareOpen(true)}
            className="inline-flex items-center gap-1.5 font-medium text-slate-500 transition hover:text-slate-900"
          >
            <QrCode className="h-3.5 w-3.5" />
            Share link / QR
          </button>
        </div>
      </div>

      <ShareModal
        isOpen={isShareOpen}
        onClose={() => setIsShareOpen(false)}
        slug={poll.slug}
        question={poll.question}
      />
    </main>
  );
}
