export function DashboardSkeleton() {
  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {[1, 2, 3].map((i) => (
        <div
          key={i}
          className="animate-pulse rounded-2xl border border-slate-200 bg-white p-5"
        >
          <div className="flex items-center justify-between">
            <div className="h-5 w-14 rounded-full bg-slate-100" />
            <div className="h-4 w-16 rounded bg-slate-100" />
          </div>
          <div className="mt-4 h-5 w-4/5 rounded bg-slate-100" />
          <div className="mt-2 h-5 w-2/3 rounded bg-slate-100" />
          <div className="mt-5 flex gap-4">
            <div className="h-4 w-16 rounded bg-slate-100" />
            <div className="h-4 w-20 rounded bg-slate-100" />
          </div>
          <div className="mt-5 flex items-center justify-between border-t border-slate-100 pt-4">
            <div className="h-8 w-28 rounded-lg bg-slate-100" />
            <div className="h-8 w-16 rounded-lg bg-slate-100" />
          </div>
        </div>
      ))}
    </div>
  );
}

export function LivePollSkeleton() {
  return (
    <div className="mx-auto max-w-2xl px-4 py-10 sm:py-16">
      <div className="animate-pulse rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-8">
        <div className="flex items-center justify-between">
          <div className="h-6 w-20 rounded-full bg-slate-100" />
          <div className="h-6 w-28 rounded-full bg-slate-100" />
        </div>
        <div className="mt-6 h-8 w-4/5 rounded-lg bg-slate-100" />
        <div className="mt-2 h-8 w-1/2 rounded-lg bg-slate-100" />
        <div className="mt-8 space-y-3">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="h-14 w-full rounded-xl bg-slate-100" />
          ))}
        </div>
      </div>
    </div>
  );
}
