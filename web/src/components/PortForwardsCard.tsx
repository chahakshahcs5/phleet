import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Plus, RefreshCw, Trash2, X } from 'lucide-react'
import { useState } from 'react'
import { api } from '../api'
import type { PortForward, ProjectView, VerifyResult } from '../types'
import { Badge, Button, Card, Spinner, cn } from './ui'

const cardLabel = 'text-[10px] font-medium tracking-widest text-zinc-500 uppercase'
const cardInput =
  'w-full rounded-lg border border-zinc-800 bg-zinc-950/70 px-2.5 py-1.5 font-mono text-[11px] text-zinc-200 placeholder:text-zinc-600 focus:border-emerald-500/50 focus:outline-none'

export function PortForwardsCard({ project }: { project: ProjectView }) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [proto, setProto] = useState<'tcp' | 'udp'>('tcp')
  const [publicPort, setPublicPort] = useState('')
  const [targetPort, setTargetPort] = useState('')
  const [allowlist, setAllowlist] = useState('')
  const [error, setError] = useState('')
  const [results, setResults] = useState<Record<string, VerifyResult>>({})
  const [verifyErrors, setVerifyErrors] = useState<Record<string, string>>({})

  const forwards = useQuery({
    queryKey: ['project-forwards', project.id],
    queryFn: () => api.projectPortForwards(project.id),
    refetchInterval: 10000,
  })

  const invalidate = () => qc.invalidateQueries({ queryKey: ['project-forwards', project.id] })

  const create = useMutation({
    mutationFn: () => {
      const pub = publicPort.trim() ? Number(publicPort) : undefined
      if (pub !== undefined && (!Number.isInteger(pub) || pub < 1 || pub > 65535)) {
        throw new Error('Public port must be 1-65535 or blank for automatic.')
      }
      const tgt = targetPort.trim() ? Number(targetPort) : 0
      if (!Number.isInteger(tgt) || tgt < 0 || tgt > 65535) {
        throw new Error('Target port must be 1-65535 or blank for the app’s managed port.')
      }
      return api.createProjectPortForward(project.id, {
        name: name.trim(),
        protocol: proto,
        publicPort: pub,
        targetPort: tgt,
        ipAllowlist: allowlist.trim(),
      })
    },
    onSuccess: () => {
      setError('')
      setName('')
      setPublicPort('')
      setTargetPort('')
      setAllowlist('')
      invalidate()
    },
    onError: (e) => setError(String((e as Error)?.message || e)),
  })

  const toggle = useMutation({
    mutationFn: (f: PortForward) => api.updateProjectPortForward(project.id, f.id, { enabled: !f.enabled }),
    onSuccess: invalidate,
    onError: (e) => setError(String((e as Error)?.message || e)),
  })

  const remove = useMutation({
    mutationFn: (f: PortForward) => api.deleteProjectPortForward(project.id, f.id),
    onSuccess: invalidate,
    onError: (e) => setError(String((e as Error)?.message || e)),
  })

  const verify = useMutation({
    mutationFn: (f: PortForward) => api.verifyProjectPortForward(project.id, f.id),
    onSuccess: (res, f) => {
      setVerifyErrors((prev) => ({ ...prev, [f.id]: '' }))
      setResults((prev) => ({ ...prev, [f.id]: res.result }))
    },
    onError: (e, f) => {
      setResults((prev) => {
        const next = { ...prev }
        delete next[f.id]
        return next
      })
      setVerifyErrors((prev) => ({ ...prev, [f.id]: String((e as Error)?.message || e) }))
    },
  })

  if (project.kind === 'stack' || project.kind === 'worker') return null
  const list = forwards.data?.forwards ?? []

  return (
    <Card className="p-4 lg:col-span-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <div className={cardLabel}>Port forwards</div>
          <Badge tone="neutral">{list.length} configured</Badge>
        </div>
        <span className="text-[10px] text-zinc-600">raw TCP/UDP ports → additional app ports</span>
      </div>
      <p className="mt-1.5 text-[10px] leading-relaxed text-zinc-500">
        Forward a public TCP or UDP port to any loopback port your app listens on (leave the target blank for the
        managed placement port). Target ports are added to the phone’s tunnel allowlist automatically.
      </p>

      <div className="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-6">
        <input className={cardInput} placeholder="name (optional)" value={name} onChange={(e) => setName(e.target.value)} />
        <select className={cardInput} value={proto} onChange={(e) => setProto(e.target.value as 'tcp' | 'udp')}>
          <option value="tcp">TCP</option>
          <option value="udp">UDP</option>
        </select>
        <input className={cardInput} placeholder="public port (auto)" value={publicPort} onChange={(e) => setPublicPort(e.target.value)} />
        <input className={cardInput} placeholder="target port (managed)" value={targetPort} onChange={(e) => setTargetPort(e.target.value)} />
        <input className={cardInput} placeholder="IP allowlist (optional)" value={allowlist} onChange={(e) => setAllowlist(e.target.value)} />
        <Button size="sm" disabled={create.isPending} onClick={() => create.mutate()}>
          {create.isPending ? <Spinner className="h-3 w-3" /> : <Plus size={12} />}
          Add forward
        </Button>
      </div>
      {error ? <div className="mt-2 rounded-lg border border-red-900/40 bg-red-500/5 px-3 py-2 text-[11px] text-red-300">{error}</div> : null}

      {list.length > 0 ? (
        <div className="mt-3 divide-y divide-zinc-800/60 rounded-lg border border-zinc-800/70">
          {list.map((f) => {
            const res = results[f.id]
            const verr = verifyErrors[f.id]
            const failed = res?.checks.filter((c) => c.status === 'fail').length ?? 0
            return (
              <div key={f.id} className="px-3 py-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="truncate text-[11px] text-zinc-200">{f.name || `${f.protocol.toUpperCase()} :${f.publicPort}`}</span>
                      <Badge tone="neutral">
                        {f.protocol.toUpperCase()} :{f.publicPort} → :{f.targetPort || 'managed'}
                      </Badge>
                      {f.ipAllowlist ? <Badge tone="info">allowlist</Badge> : null}
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Button size="sm" variant="ghost" disabled={verify.isPending} onClick={() => verify.mutate(f)}>
                      {verify.isPending && verify.variables?.id === f.id ? <Spinner className="h-3 w-3" /> : <RefreshCw size={11} />}
                      Verify
                    </Button>
                    <button
                      type="button"
                      disabled={toggle.isPending}
                      onClick={() => toggle.mutate(f)}
                      className={cn(
                        'rounded-full border px-2 py-0.5 text-[10px] transition-colors disabled:opacity-50',
                        f.enabled
                          ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/20'
                          : 'border-zinc-700 bg-zinc-900 text-zinc-400 hover:border-zinc-600',
                      )}
                    >
                      {f.enabled ? 'enabled' : 'disabled'}
                    </button>
                    <button
                      type="button"
                      onClick={() => remove.mutate(f)}
                      className="rounded p-1.5 text-zinc-500 transition-colors hover:bg-red-500/10 hover:text-red-300"
                      title="Delete port forward"
                    >
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
                {verr ? <div className="mt-2 text-[10px] text-red-300">{verr}</div> : null}
                {res ? (
                  <div className="mt-2 rounded-md border border-zinc-800/70 bg-zinc-950/40 px-2.5 py-1.5 text-[10px]">
                    <div className="flex items-center gap-1.5 text-zinc-300">
                      {res.ok ? <Check size={11} className="text-emerald-400" /> : <X size={11} className="text-red-400" />}
                      {res.ok ? 'verified' : `${failed} check${failed === 1 ? '' : 's'} failed`}
                    </div>
                    <div className="mt-1 grid gap-0.5">
                      {res.checks.map((c, i) => (
                        <div key={`${i}-${c.name}`} className="flex gap-1.5 text-zinc-500">
                          <span className={c.status === 'ok' ? 'text-emerald-400' : c.status === 'fail' ? 'text-red-400' : 'text-amber-400'}>
                            {c.status}
                          </span>
                          <span className="text-zinc-400">{c.name}</span>
                          {c.detail ? <span className="truncate font-mono">— {c.detail}</span> : null}
                        </div>
                      ))}
                    </div>
                  </div>
                ) : null}
              </div>
            )
          })}
        </div>
      ) : (
        <p className="mt-3 text-[11px] text-zinc-600">No extra ports forwarded for this project.</p>
      )}
    </Card>
  )
}
