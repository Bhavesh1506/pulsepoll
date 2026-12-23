import { Check, Crown } from 'lucide-react';
import type { PollOption } from '../api/types';

interface ResultBarsProps {
  options: PollOption[];
  totalVotes: number;
  votedOptionId?: string;
}

export function ResultBars({ options, totalVotes, votedOptionId }: ResultBarsProps) {
  const maxVotes = options.reduce((max, opt) => Math.max(max, opt.votes ?? 0), 0);

  return (
    <div className="space-y-3">
      {options.map((option) => {
        const count = option.votes ?? 0;
        const pct = totalVotes > 0 ? Math.round((count / totalVotes) * 100) : 0;
        const isLeading = totalVotes > 0 && count === maxVotes && count > 0;
        const isUserChoice = votedOptionId === option.id;

        return (
          <div
            key={option.id}
            className={`relative overflow-hidden rounded-xl border bg-white p-4 transition-colors ${
              isUserChoice
                ? 'border-indigo-300 ring-1 ring-indigo-200/80'
                : isLeading
                  ? 'border-slate-300'
                  : 'border-slate-200'
            }`}
          >
            {/* Animated progress fill */}
            <div
              className={`absolute inset-y-0 left-0 transition-all duration-500 ease-out ${
                isUserChoice
                  ? 'bg-indigo-100/80'
                  : isLeading
                    ? 'bg-slate-100'
                    : 'bg-slate-50'
              }`}
              style={{ width: `${pct}%` }}
              aria-hidden="true"
            />

            <div className="relative flex items-center justify-between gap-4">
              <div className="flex min-w-0 flex-1 items-center gap-2.5">
                <span
                  className={`truncate text-sm font-medium sm:text-base ${
                    isUserChoice || isLeading ? 'text-slate-900' : 'text-slate-700'
                  }`}
                >
                  {option.text}
                </span>

                {isUserChoice && (
                  <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-indigo-600 px-2 py-0.5 text-[11px] font-medium text-white">
                    <Check className="h-3 w-3" />
                    Your vote
                  </span>
                )}

                {isLeading && !isUserChoice && (
                  <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-slate-900 px-2 py-0.5 text-[11px] font-medium text-white">
                    <Crown className="h-3 w-3" />
                    Leading
                  </span>
                )}
              </div>

              <div className="flex shrink-0 items-baseline gap-2 tabular-nums">
                <span className="text-xs font-medium text-slate-500">
                  {count.toLocaleString()} {count === 1 ? 'vote' : 'votes'}
                </span>
                <span
                  className={`w-11 text-right text-sm font-semibold sm:text-base ${
                    isUserChoice
                      ? 'text-indigo-700'
                      : isLeading
                        ? 'text-slate-900'
                        : 'text-slate-600'
                  }`}
                >
                  {pct}%
                </span>
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
}
