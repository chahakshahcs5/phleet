import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Save } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api } from '../api'
import { Badge, Button, Card, cn } from './ui'
import type { Addon } from '../types'

const cardLabel = 'text-[10px] font-medium tracking-widest text-zinc-500 uppercase'
const cardInput =
  'w-full rounded-lg border border-zinc-800 bg-zinc-950/70 px-2.5 py-1.5 font-mono text-[11px] text-zinc-200 placeholder:text-zinc-600 focus:border-emerald-500/50 focus:outline-none'

type Proto = 'tcp' | 'udp' | 'both'

function normProto(p?: string): Proto {
  if (p === 'udp' || p === 'both') return p
  return 'tcp'
}

function protoLabel(p: Proto): string {
  if (p === 'both') return 'TCP+UDP'
  return p.toUpperCase()
}

function parsePort(raw: string, label: string): { ok: true; value: number } | { ok: false; error: string } {
  const s = raw.trim()
  if (!s) return { ok: true, value: 0 }
  const n = Number(s)
  if (!Number.isInteger(n) || n < 1 || n > 65535) {
    return { ok: false, error: `${label} must be a whole number between 1 and 65535 (or blank for default).` }
  }
  return { ok: true, value: n }
}

export function PortExposureCard({
  item,
  invalidateKeys,
}: {
  item: Addon
  invalidateKeys: string[][]
}) {
  const qc = useQueryClient()
  const [allowlist, setAllowlist] = useState(item.publicIpAllowlist ?? '')
  const [portInput, setPortInput] = useState(item.publicPort ? String(item.publicPort) : '')
  const [targetInput, setTargetInput] = useState(item.publicTargetPort ? String(item.publicTargetPort) : '')
  const [proto, setProto] = useState<Proto>(normProto(item.publicProto))
  const [localError, setLocalError] = useState('')
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    setAllowlist(item.publicIpAllowlist ?? '')
    setPortInput(item.publicPort ? String(item.publicPort) : '')
    setTargetInput(item.publicTargetPort ? String(item.publicTargetPort) : '')
    setProto(normProto(item.publicProto))
    setLocalError('')
  }, [item.id, item.publicIpAllowlist, item.publicPort, item.publicProto, item.publicTargetPort])

  const invalidateAll = () => {
    for (const key of invalidateKeys) {
      qc.invalidateQueries({ queryKey: key })
    }
  }

  const toggle = useMutation({
    mutationFn: (payload: {
      next: boolean
      publicPort?: number
      publicProto?: Proto
      publicTargetPort?: number
    }) =>
      api.updateAddonPolicy(item.id, {
        publicExposed: payload.next,
        publicPort: payload.publicPort,
        publicProto: payload.publicProto,
        publicTargetPort: payload.publicTargetPort,
        publicIpAllowlist: allowlist.trim(),
      }),
    onSuccess: invalidateAll,
  })

  const saveSettings = useMutation({
    mutationFn: (payload: { publicPort: number; publicProto: Proto; publicTargetPort: number }) =>
      api.updateAddonPolicy(item.id, {
        publicPort: payload.publicPort,
        publicProto: payload.publicProto,
        publicTargetPort: payload.publicTargetPort,
        publicIpAllowlist: allowlist.trim(),
      }),
    onSuccess: invalidateAll,
  })

  if (item.embedded || item.kind === 'objectstore' || !item.bridgePort) {
    return null
  }

  const exposed = !!item.publicExposed
  const publicPort = item.publicPort || item.bridgePort
  const activeProto = normProto(item.publicProto)
  const activeTarget = item.publicTargetPort || item.port
  const endpoint = item.publicEndpoint || (exposed ? `${item.hostname || '<host>'}:${publicPort}` : '')
  const busy = toggle.isPending || saveSettings.isPending

  const parseFields = () => {
    const pub = parsePort(portInput, 'Public port')
    if (!pub.ok) return pub
    const tgt = parsePort(targetInput, 'Phone target port')
    if (!tgt.ok) return tgt
    return { ok: true as const, publicPort: pub.value, targetPort: tgt.value }
  }

  const handleToggle = () => {
    setLocalError('')
    if (!exposed) {
      const parsed = parseFields()
      if (!parsed.ok) {
        setLocalError(parsed.error)
        return
      }
      toggle.mutate({
        next: true,
        publicPort: parsed.publicPort,
        publicProto: proto,
        publicTargetPort: parsed.targetPort,
      })
      return
    }
    toggle.mutate({ next: false })
  }

  const handleSave = () => {
    setLocalError('')
    const parsed = parseFields()
    if (!parsed.ok) {
      setLocalError(parsed.error)
      return
    }
    saveSettings.mutate({
      publicPort: parsed.publicPort,
      publicProto: proto,
      publicTargetPort: parsed.targetPort,
    })
  }

  const copyEndpoint = () => {
    if (!endpoint) return
    navigator.clipboard?.writeText(endpoint).then(() => {
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    })
  }

  return (
    <Card className="p-4 lg:col-span-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <div className={cardLabel}>Public port exposure</div>
          <Badge tone={exposed ? 'warn' : 'neutral'}>
            {exposed ? `exposed ${protoLabel(activeProto)} :${publicPort}` : 'private (loopback only)'}
          </Badge>
        </div>

        <button
          type="button"
          role="switch"
          aria-checked={exposed}
          aria-label={exposed ? 'Disable public port exposure' : 'Enable public port exposure'}
          disabled={busy}
          onClick={handleToggle}
          className={cn(
            'inline-flex items-center gap-2 rounded-full border px-2.5 py-1 text-[11px] font-medium transition-colors disabled:opacity-50',
            exposed
              ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/20'
              : 'border-zinc-700 bg-zinc-900 text-zinc-400 hover:border-zinc-600 hover:text-zinc-200',
          )}
        >
          <span
            className={cn(
              'relative inline-flex h-4 w-7 items-center rounded-full transition-colors',
              exposed ? 'bg-emerald-500' : 'bg-zinc-700',
            )}
          >
            <span
              className={cn(
                'inline-block h-3 w-3 transform rounded-full bg-white transition-transform',
                exposed ? 'translate-x-3.5' : 'translate-x-0.5',
              )}
            />
          </span>
          {toggle.isPending ? 'Updating…' : exposed ? 'Exposed' : 'Private'}
        </button>
      </div>

      <p className="mt-1.5 text-[10px] text-zinc-500">
        {exposed ? (
          <>
            Forwarding <span className="font-mono text-zinc-300">{protoLabel(activeProto)} :{publicPort}</span> → local
            bridge <span className="font-mono text-zinc-300">127.0.0.1:{item.bridgePort}</span> → phone{' '}
            <span className="font-mono text-zinc-300">:{activeTarget}</span>. Set an IP/CIDR allowlist or toggle off for
            services without authentication.
          </>
        ) : (
          <>
            Off by default. Local bridge stays on{' '}
            <span className="font-mono text-zinc-300">127.0.0.1:{item.bridgePort}</span> → phone{' '}
            <span className="font-mono text-zinc-300">:{activeTarget}</span>. Pick protocol/ports below, then toggle on
            to expose.
          </>
        )}
      </p>

      {exposed && endpoint ? (
        <div className="mt-2.5 flex flex-wrap items-center gap-2 rounded-lg bg-zinc-950/60 px-2.5 py-1.5 ring-1 ring-zinc-800/80">
          <span className="text-[10px] text-zinc-500 uppercase">Public endpoint</span>
          <span className="font-mono text-[11px] text-emerald-300/90">{endpoint}</span>
          <span className="rounded bg-zinc-800/80 px-1.5 py-0.5 font-mono text-[9px] text-zinc-400">
            {protoLabel(activeProto)}
          </span>
          <button
            type="button"
            onClick={copyEndpoint}
            className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] text-zinc-400 transition-colors hover:bg-zinc-800 hover:text-zinc-200"
            title={`Copy ${endpoint}`}
            aria-label="Copy public endpoint"
          >
            {copied ? <Check size={11} className="text-emerald-400" /> : <Copy size={11} />}
            {copied ? 'copied' : 'copy'}
          </button>
        </div>
      ) : null}

      <div className="mt-3 grid gap-2 sm:grid-cols-[140px_140px_160px_1fr_auto] sm:items-end">
        <div>
          <div className="mb-1 text-[10px] text-zinc-500">Protocol</div>
          <select
            className={cardInput}
            value={proto}
            onChange={(e) => setProto(normProto(e.target.value))}
          >
            <option value="tcp">TCP</option>
            <option value="udp">UDP</option>
            <option value="both">TCP + UDP</option>
          </select>
        </div>
        <div>
          <div className="mb-1 text-[10px] text-zinc-500">Public port</div>
          <input
            className={cardInput}
            type="number"
            min={1}
            max={65535}
            placeholder="auto"
            value={portInput}
            onChange={(e) => setPortInput(e.target.value)}
          />
        </div>
        <div>
          <div className="mb-1 text-[10px] text-zinc-500">Phone target port</div>
          <input
            className={cardInput}
            type="number"
            min={1}
            max={65535}
            placeholder={`default (${item.port})`}
            value={targetInput}
            onChange={(e) => setTargetInput(e.target.value)}
          />
        </div>
        <div className="min-w-[180px]">
          <div className="mb-1 text-[10px] text-zinc-500">Allowed IPs / CIDRs (optional)</div>
          <input
            className={cardInput}
            placeholder="e.g. 203.0.113.10, 10.0.0.0/8"
            value={allowlist}
            onChange={(e) => setAllowlist(e.target.value)}
          />
        </div>
        <Button size="sm" onClick={handleSave} disabled={busy}>
          <Save size={12} /> Save settings
        </Button>
      </div>

      {item.extraPorts && item.extraPorts.length > 0 ? (
        <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[10px] text-zinc-500">
          <span>Service extra ports on phone:</span>
          {item.extraPorts.map((ep) => (
            <button
              key={ep}
              type="button"
              onClick={() => {
                setTargetInput(String(ep))
                if (ep === 5353) setProto('both')
              }}
              className="rounded border border-zinc-800 bg-zinc-900/70 px-1.5 py-0.5 font-mono text-[10px] text-emerald-300/90 hover:border-emerald-500/40 hover:text-emerald-200"
            >
              Use :{ep}{ep === 5353 ? ' (DNS TCP+UDP)' : ''}
            </button>
          ))}
        </div>
      ) : null}

      <p className="mt-1.5 text-[10px] text-zinc-600">
        Leave public port blank for auto-assign from tunnel-gate. Specific ports (e.g. 53, 5353) require{' '}
        <span className="font-mono">allowSpecificPorts: true</span> on tunnel-gate. Local bridge{' '}
        <span className="font-mono">127.0.0.1:{item.bridgePort}</span> stays unchanged.
      </p>

      {localError ? <p className="mt-2 text-[10px] text-red-400">{localError}</p> : null}
      {toggle.isError ? <p className="mt-2 text-[10px] text-red-400">{String(toggle.error)}</p> : null}
      {saveSettings.isError ? <p className="mt-2 text-[10px] text-red-400">{String(saveSettings.error)}</p> : null}
    </Card>
  )
}
