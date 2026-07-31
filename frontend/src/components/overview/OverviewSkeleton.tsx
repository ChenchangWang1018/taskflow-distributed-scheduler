import { Skeleton } from '../ui/Skeleton'

export function OverviewSkeleton() {
  return (
    <div aria-label="Loading overview" className="space-y-6">
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">{Array.from({ length: 4 }, (_, index) => <Skeleton key={index} className="h-36" />)}</div>
      <div className="grid gap-6 xl:grid-cols-[1.35fr_.85fr]"><Skeleton className="h-80" /><Skeleton className="h-80" /></div>
      <Skeleton className="h-72" />
    </div>
  )
}
