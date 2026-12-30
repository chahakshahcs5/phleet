import { useMutation } from '@tanstack/react-query'
import { AlertTriangle, Check, Minus, RefreshCw, X } from 'lucide-react'
import { useState } from 'react'
import { api } from '../api'
import { time } from '../lib/format'
import { Badge, Button, Card, Spinner, cn } from './ui'
import type { VerifyCheck, VerifyResult } from '../types'

const cardLabel = 'text-[10px] font-medium tracking-widest text-zinc-500 uppercase'

function StatusIcon({ status }: { status: string }) {
  switch (status) {
    case 'ok':
      return <Check size={12} className="text-emerald-400" />
    case 'fail':
      return <X size={12} className="text-red-400" />
    case 'warn':
      return <AlertTriangle size={12} className="text-amber-400" />
    default:
      return <Minus size={12} className="text-zinc-500" />
  }
}

function statusTone(status: string) {
  switch (status) {
    case 'ok':
      return 'border-emerald-500/25 bg-emerald-500/5'
    case 'fail':
      return 'border-red-500/25 bg-red-500/5'
    case 'warn':
      return 'border-amber-500/25 bg-amber-500/5'
    default:
      return 'border-zinc-800/70 bg-zinc-900/30'
  }
}

export function VerifyCard({
  scope,
  id,
  className,
}: {
  scope: 'addon' | 'service'
  id: string
  className?: string
}) {
  const [result, setResult] = useState<VerifyResult | null>(null)
  const [error, setError] = useState('')

  const run = useMutation({
    mutationFn: () => (scope === 'addon' ? api.verifyAddon(id) : api.verifyService(id)),
    onSuccess: (res) => {
      setError('')
      setResult(res.result)
    },
    onError: (e) => {
      setResult(null)
      setError(String((e as Error)?.message || e))
    },
  })

  const failed = result ? result.checks.filter((c) => c.status === 'fail').length : 0
  const warned = result ? result.checks.filter((c) => c.status === 'warn').length : 0

  return (
    <Card className={cn('p-4', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <div className={cardLabel}>Verification</div>
          {result ? (
            result.ok ? (
              <Badge tone="good">
                verified{warned ? ` · ${warned} warning${warned === 1 ? '' : 's'}` : ''}
              </Badge>
            ) : (
              <Badge tone="bad">
                failed · {failed} check{failed === 1 ? '' : 's'}
              </Badge>
            )
          ) : (
            <Badge tone="neutral">not checked</Badge>
          )}
          {result ? <span className="text-[10px] text-zinc-600">last checked {time(result.checkedAt)}</span> : null}
        </div>
        <Button size="sm" disabled={run.isPending} onClick={() => run.mutate()}>
          {run.isPending ? <Spinner className="h-3 w-3" /> : <RefreshCw size={12} />}
          {run.isPending ? 'Checking…' : 'Run verification'}
        </Button>
      </div>
      <p className="mt-1.5 text-[10px] leading-relaxed text-zinc-500">
        Checks the stored configuration, phone placement, live process/health/listeners, managed exposures, tunnel routes
        and public reachability.
      </p>

      {error ? <div className="mt-3 rounded-lg border border-red-900/40 bg-red-500/5 px-3 py-2 text-[11px] text-red-300">{error}</div> : null}

      {result ? (
        <div className="mt-3 divide-y divide-zinc-800/60 overflow-hidden rounded-lg border border-zinc-800/70">
          {result.checks.map((c: VerifyCheck, idx: number) => (
            <div key={`${idx}-${c.name}`} className={cn('flex items-start gap-2 border-l-2 px-3 py-2', statusTone(c.status))}>
              <div className="mt-0.5 shrink-0">
                <StatusIcon status={c.status} />
              </div>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-[11px] text-zinc-200">{c.name}</span>
                  {c.durationMs ? <span className="text-[9px] text-zinc-600">{c.durationMs} ms</span> : null}
                </div>
                {c.detail ? <div className="mt-0.5 font-mono text-[10px] break-words text-zinc-500">{c.detail}</div> : null}
              </div>
            </div>
          ))}
        </div>
      ) : null}
    </Card>
  )
}
