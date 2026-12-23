import { Link } from 'react-router-dom';
import {
  BarChart2,
  Clock,
  ExternalLink,
  Lock,
  Play,
  QrCode,
  Trash2,
  Users,
} from 'lucide-react';
import type { Poll } from '../api/types';

interface PollCardProps {
  poll: Poll;
  isUpdatingStatus: boolean;
  onShare: (poll: Poll) => void;
  onToggleStatus: (poll: Poll) => void;
  onDelete: (poll: Poll) => void;
}

function formatRelativeDate(iso: string): string {
  const date = new Date(iso);
  const diffMs = Date.now() - date.getTime();
  const diffMin = Math.floor(diffMs / 60000);
  if (diffMin < 1) return 'Just now';
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h ago`;
  return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

export function PollCard({
  poll,
  isUpdatingStatus,
  onShare,
  onToggleStatus,
  onDelete,
}: PollCardProps) {
  const isExpired = Boolean(poll.expires_at && new Date(poll.expires_at).getTime() <= Date.now());
  const isLive = poll.status === 'open' && !isExpired;

  return (
    <article className="group flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-5 shadow-sm transition hover:border-slate-300 hover:shadow-md">
      <div>
        <div className="flex items-start justify-between gap-3">
          <span
            className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ring-1 ring-inset ${
              isLive
                ? 'bg-emerald-50 text-emerald-700 ring-emerald-200'
                : isExpired
                  ? 'bg-amber-50 text-amber-700 ring-amber-200'
                  : 'bg-slate-100 text-slate-600 ring-slate-200'
            }`}
          >
            {isLive && <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-500" />}
            {isLive ? 'Live' : isExpired ? 'Expired' : 'Closed'}
          </span>

          <span className="font-mono text-xs text-slate-400">/{poll.slug}</span>
        </div>

        <Link to={`/p/${poll.slug}`} className="mt-3 block">
          <h3 className="line-clamp-2 text-base font-semibold leading-snug text-slate-900 transition group-hover:text-indigo-700">
            {poll.question}
          </h3>
        </Link>

        {/* Stats row */}
        <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-slate-500 tabular-nums">
          <span className="inline-flex items-center gap-1.5 font-medium text-slate-700">
            <BarChart2 className="h-3.5 w-3.5 text-slate-400" />
            {poll.total_votes.toLocaleString()} {poll.total_votes === 1 ? 'vote' : 'votes'}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Users className="h-3.5 w-3.5 text-slate-400" />
            {poll.live_viewers} watching
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Clock className="h-3.5 w-3.5 text-slate-400" />
            {formatRelativeDate(poll.created_at)}
          </span>
        </div>

        {poll.expires_at && (
          <p className="mt-2 text-xs text-slate-400">
            {isExpired ? 'Expired' : 'Expires'}{' '}
            {new Date(poll.expires_at).toLocaleString(undefined, {
              month: 'short',
              day: 'numeric',
              hour: 'numeric',
              minute: '2-digit',
            })}
          </p>
        )}
      </div>

      {/* Actions */}
      <div className="mt-5 flex items-center justify-between gap-2 border-t border-slate-100 pt-4">
        <div className="flex items-center gap-1.5">
          <Link
            to={`/p/${poll.slug}`}
            className="inline-flex items-center gap-1.5 rounded-lg bg-slate-900 px-3 py-1.5 text-xs font-medium text-white transition hover:bg-slate-800"
          >
            <ExternalLink className="h-3.5 w-3.5" />
            Open
          </Link>
          <button
            type="button"
            onClick={() => onShare(poll)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
            title="Share & QR code"
          >
            <QrCode className="h-3.5 w-3.5" />
            Share
          </button>
        </div>

        <div className="flex items-center gap-1">
          <button
            type="button"
            disabled={isUpdatingStatus || (isExpired && poll.status === 'closed')}
            onClick={() => onToggleStatus(poll)}
            className="inline-flex items-center gap-1 rounded-lg px-2 py-1.5 text-xs font-medium text-slate-600 transition hover:bg-slate-100 hover:text-slate-900 disabled:cursor-not-allowed disabled:opacity-40"
            title={
              isExpired
                ? 'Cannot reopen an expired poll'
                : isLive
                  ? 'Close poll'
                  : 'Reopen poll'
            }
          >
            {isLive ? <Lock className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {isLive ? 'Close' : 'Reopen'}
          </button>
          <button
            type="button"
            onClick={() => onDelete(poll)}
            className="rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600"
            title="Delete poll"
            aria-label="Delete poll"
          >
            <Trash2 className="h-4 w-4" />
          </button>
        </div>
      </div>
    </article>
  );
}
