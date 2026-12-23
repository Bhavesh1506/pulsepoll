import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { BarChart3, Plus, RefreshCw } from 'lucide-react';
import { pollsApi } from '../api/polls';
import { ApiError } from '../api/client';
import type { Poll } from '../api/types';
import { PollCard } from '../components/PollCard';
import { ShareModal } from '../components/ShareModal';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { DashboardSkeleton } from '../components/Skeletons';
import { useToast } from '../context/ToastContext';

export function DashboardPage() {
  const { success, error: toastError } = useToast();
  const [polls, setPolls] = useState<Poll[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [loadError, setLoadError] = useState('');

  const [sharePoll, setSharePoll] = useState<Poll | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Poll | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);
  const [updatingStatusId, setUpdatingStatusId] = useState<string | null>(null);

  const fetchPolls = useCallback(async (isManual = false) => {
    if (isManual) setIsRefreshing(true);
    setLoadError('');
    try {
      const res = await pollsApi.listMine();
      setPolls(res.polls ?? []);
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : 'Failed to load your polls.';
      setLoadError(msg);
      if (isManual) toastError(msg);
    } finally {
      setIsLoading(false);
      setIsRefreshing(false);
    }
  }, [toastError]);

  useEffect(() => {
    fetchPolls();
  }, [fetchPolls]);

  const handleToggleStatus = async (poll: Poll) => {
    const nextStatus = poll.status === 'open' ? 'closed' : 'open';
    setUpdatingStatusId(poll.id);
    try {
      const res = await pollsApi.updateStatus(poll.id, nextStatus);
      setPolls((prev) => prev.map((p) => (p.id === poll.id ? res.poll : p)));
      success(nextStatus === 'closed' ? 'Poll closed.' : 'Poll reopened and live.');
    } catch (err) {
      toastError(err instanceof ApiError ? err.message : 'Could not update poll status.');
    } finally {
      setUpdatingStatusId(null);
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return;
    setIsDeleting(true);
    try {
      await pollsApi.delete(deleteTarget.id);
      setPolls((prev) => prev.filter((p) => p.id !== deleteTarget.id));
      success('Poll deleted permanently.');
      setDeleteTarget(null);
    } catch (err) {
      toastError(err instanceof ApiError ? err.message : 'Could not delete poll.');
    } finally {
      setIsDeleting(false);
    }
  };

  const totalVotes = polls.reduce((sum, p) => sum + p.total_votes, 0);
  const liveCount = polls.filter((p) => p.status === 'open').length;

  return (
    <main className="mx-auto max-w-6xl px-4 py-10 sm:px-6">
      {/* Header */}
      <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
            Your polls
          </h1>
          <p className="mt-1 text-sm text-slate-500">
            Create, share, and manage your live audience polls.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => fetchPolls(true)}
            disabled={isRefreshing}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 shadow-sm transition hover:bg-slate-50 disabled:opacity-60"
          >
            <RefreshCw className={`h-4 w-4 ${isRefreshing ? 'animate-spin' : ''}`} />
            Refresh
          </button>
          <Link
            to="/create"
            className="inline-flex items-center gap-1.5 rounded-xl bg-slate-900 px-4 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-slate-800"
          >
            <Plus className="h-4 w-4" />
            Create poll
          </Link>
        </div>
      </div>

      {/* Summary metrics */}
      {!isLoading && polls.length > 0 && (
        <div className="mt-6 grid grid-cols-3 gap-3 sm:gap-4">
          <div className="rounded-2xl border border-slate-200 bg-white p-4">
            <p className="text-xs font-medium text-slate-500">Total polls</p>
            <p className="mt-1 text-2xl font-bold text-slate-900 tabular-nums">{polls.length}</p>
          </div>
          <div className="rounded-2xl border border-slate-200 bg-white p-4">
            <p className="text-xs font-medium text-slate-500">Live now</p>
            <p className="mt-1 text-2xl font-bold text-emerald-600 tabular-nums">{liveCount}</p>
          </div>
          <div className="rounded-2xl border border-slate-200 bg-white p-4">
            <p className="text-xs font-medium text-slate-500">Total votes</p>
            <p className="mt-1 text-2xl font-bold text-slate-900 tabular-nums">
              {totalVotes.toLocaleString()}
            </p>
          </div>
        </div>
      )}

      {/* Content */}
      <div className="mt-8">
        {isLoading ? (
          <DashboardSkeleton />
        ) : loadError ? (
          <div className="rounded-2xl border border-rose-200 bg-rose-50 p-8 text-center">
            <p className="text-sm font-medium text-rose-700">{loadError}</p>
            <button
              type="button"
              onClick={() => fetchPolls(true)}
              className="mt-4 rounded-xl bg-white px-4 py-2 text-sm font-medium text-rose-700 shadow-sm ring-1 ring-inset ring-rose-200 transition hover:bg-rose-100"
            >
              Try again
            </button>
          </div>
        ) : polls.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-20 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-slate-100 text-slate-500">
              <BarChart3 className="h-6 w-6" />
            </div>
            <h2 className="mt-4 text-lg font-semibold text-slate-900">No polls yet</h2>
            <p className="mt-1.5 max-w-sm text-sm text-slate-500">
              Create your first live poll in seconds and share a link or QR code with your audience.
            </p>
            <Link
              to="/create"
              className="mt-6 inline-flex items-center gap-1.5 rounded-xl bg-slate-900 px-5 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-slate-800"
            >
              <Plus className="h-4 w-4" />
              Create your first poll
            </Link>
          </div>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {polls.map((poll) => (
              <PollCard
                key={poll.id}
                poll={poll}
                isUpdatingStatus={updatingStatusId === poll.id}
                onShare={setSharePoll}
                onToggleStatus={handleToggleStatus}
                onDelete={setDeleteTarget}
              />
            ))}
          </div>
        )}
      </div>

      {/* Share / QR Modal */}
      {sharePoll && (
        <ShareModal
          isOpen={Boolean(sharePoll)}
          onClose={() => setSharePoll(null)}
          slug={sharePoll.slug}
          question={sharePoll.question}
        />
      )}

      {/* Delete Confirmation */}
      <ConfirmDialog
        isOpen={Boolean(deleteTarget)}
        title="Delete this poll?"
        description={
          deleteTarget
            ? `"${deleteTarget.question}" and all its recorded votes will be permanently deleted.`
            : ''
        }
        confirmLabel="Delete poll"
        isLoading={isDeleting}
        onConfirm={handleConfirmDelete}
        onCancel={() => setDeleteTarget(null)}
      />
    </main>
  );
}
