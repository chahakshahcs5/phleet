import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Plus, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api } from '../api'
import { ConfirmDialog } from './Dialog'
import { Badge, Button, Card, Spinner, cn } from './ui'
import type { Addon, AddonExposure, ExposureInput } from '../types'

const cardLabel = 'text-[10px] font-medium tracking-widest text-zinc-500 uppercase'
const cardInput =
  'w-full rounded-lg border border-zinc-800 bg-zinc-950/70 px-2.5 py-1.5 font-mono text-[11px] text-zinc-200 placeholder:text-zinc-600 focus:border-emerald-500/50 focus:outline-none'

export function ExposureManagerCard({
  scope,
  item,
  invalidateKeys,
}: {
  scope: 'addon' | 'service'
  item: Addon
  invalidateKeys: string[][]
}) {
  const qc = useQueryClient()
  const [kind, setKind] = useState<'port' | 'tls'>('port')
  const [name, setName] = useState('')
  const [protocol, setProtocol] = useState<'tcp' | 'udp' | 'both'>('tcp')
  const [targetPort, setTargetPort] = useState(() => String(item.extraPorts?.[0]?.port ?? item.port ?? ''))
  const [publicPort, setPublicPort] = useState('')
  const [alpn, setAlpn] = useState('postgresql')
  const [tlsMode, setTlsMode] = useState<'terminate' | 'passthrough'>('terminate')
  const [domain, setDomain] = useState('')
  const [allowlist, setAllowlist] = useState('')
  const [enabled, setEnabled] = useState(true)
  const [copiedId, setCopiedId] = useState('')
  const [confirmDelete, setConfirmDelete] = useState<AddonExposure | null>(null)
  const [localError, setLocalError] = useState('')

  const query = useQuery({
    queryKey: ['exposures', scope, item.id],
    queryFn: () => (scope === 'addon' ? api.addonExposures(item.id) : api.serviceExposures(item.id)),
    enabled: !!item.id,
  })

  useEffect(() => {
    setTargetPort(String(item.extraPorts?.[0]?.port ?? item.port ?? ''))
  }, [item.id])

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ['exposures', scope, item.id] })
    for (const key of invalidateKeys) qc.invalidateQueries({ queryKey: key })
  }

  const create = useMutation({
    mutationFn: (body: ExposureInput) =>
      scope === 'addon' ? api.createAddonExposure(item.id, body) : api.createServiceExposure(item.id, body),
    onSuccess: () => {
      setLocalError('')
      setName('')
      setPublicPort('')
      setDomain('')
      setAllowlist('')
      setEnabled(true)
      invalidate()
    },
    onError: (e) => setLocalError(String((e as Error)?.message || e)),
  })

  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      scope === 'addon'
        ? api.updateAddonExposure(item.id, id, { enabled })
        : api.updateServiceExposure(item.id, id, { enabled }),
    onSuccess: invalidate,
    onError: (e) => setLocalError(String((e as Error)?.message || e)),
  })

  const remove = useMutation({
    mutationFn: (exposureId: string) =>
      scope === 'addon' ? api.deleteAddonExposure(item.id, exposureId) : api.deleteServiceExposure(item.id, exposureId),
    onSuccess: () => {
      setConfirmDelete(null)
      invalidate()
    },
    onError: (e) => {
      setConfirmDelete(null)
      setLocalError(String((e as Error)?.message || e))
    },
  })

  const exposures = query.data?.exposures ?? []
  const tlsAvailable = !!item.tunnelGateActive
  const busy = create.isPending || toggle.isPending || remove.isPending

  const copyEndpoint = (text: string, id: string) => {
    navigator.clipboard?.writeText(text).then(() => {
      setCopiedId(id)
      window.setTimeout(() => setCopiedId(''), 1500)
    })
  }

  const submit = () => {
    setLocalError('')
    const target = Number(targetPort)
    if (!Number.isInteger(target) || target < 1 || target > 65535) {
      setLocalError('Target port must be a whole number between 1 and 65535.')
      return
    }
    const body: ExposureInput = {
      name: name.trim(),
      kind,
      targetPort: target,
      enabled,
      ipAllowlist: allowlist.trim(),
    }
    if (kind === 'port') {
      body.protocol = protocol
      if (publicPort.trim()) {
        const pub = Number(publicPort)
        if (!Number.isInteger(pub) || pub < 1 || pub > 65535) {
          setLocalError('Public port must be a whole number between 1 and 65535 (or blank for auto).')
          return
        }
        body.publicPort = pub
      }
    } else {
      if (!tlsAvailable) {
        setLocalError('TLS exposures require tunnel-gate (direct edge mode) credentials on the control plane.')
        return
      }
      body.alpn = alpn.trim().toLowerCase()
      body.tlsMode = tlsMode
      if (domain.trim()) body.domain = domain.trim().toLowerCase()
    }
    create.mutate(body)
  }

  return (
    <Card className="p-4 lg:col-span-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className={cardLabel}>Additional exposures</div>
        <Badge tone="neutral">{exposures.length} configured</Badge>
      </div>
      <p className="mt-1.5 text-[10px] leading-relaxed text-zinc-500">
        Expose extra phone ports (for example DNS on 5353) or a TLS SNI/ALPN route on 443 without touching
        tunnel-client.json by hand. Each endpoint gets its own local bridge and, when tunnel-gate is configured, a
        dynamically leased public port.
      </p>

      {exposures.length > 0 ? (
        <div className="mt-3 divide-y divide-zinc-800/60 rounded-lg border border-zinc-800/70">
          {exposures.map((e) => {
            const endpoint = e.endpoint || ''
            const label =
              e.name ||
              (e.kind === 'tls' ? `TLS ${e.domain ?? ''}` : `${e.protocol?.toUpperCase() ?? 'TCP'} :${e.targetPort}`)
            return (
              <div key={e.id} className="flex flex-wrap items-center justify-between gap-2 px-3 py-2">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-[11px] text-zinc-200">{label}</span>
                    <Badge tone={e.kind === 'tls' ? 'info' : 'neutral'}>
                      {e.kind === 'tls'
                        ? `TLS ${e.alpn} · ${e.tlsMode || 'terminate'}`
                        : `${(e.protocol || 'tcp').toUpperCase()} :${e.publicPort || e.bridgePort} → :${e.targetPort}`}
                    </Badge>
                    {e.enabled ? (
                      e.active ? (
                        <Badge tone="good">active</Badge>
                      ) : (
                        <Badge tone="warn">starting</Badge>
                      )
                    ) : (
                      <Badge tone="neutral">disabled</Badge>
                    )}
                  </div>
                  <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[10px] text-zinc-500">
                    <span className="font-mono text-zinc-400">{endpoint || '—'}</span>
                    {endpoint ? (
                      <button
                        type="button"
                        onClick={() => copyEndpoint(endpoint, e.id)}
                        className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] text-zinc-400 transition-colors hover:bg-zinc-800 hover:text-zinc-200"
                        title={`Copy ${endpoint}`}
                      >
                        {copiedId === e.id ? <Check size={10} className="text-emerald-400" /> : <Copy size={10} />}
                        {copiedId === e.id ? 'copied' : 'copy'}
                      </button>
                    ) : null}
                    <span>→ phone :{e.targetPort}</span>
                    {e.ipAllowlist ? <span>· allowlist {e.ipAllowlist}</span> : null}
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => toggle.mutate({ id: e.id, enabled: !e.enabled })}
                    className={cn(
                      'rounded-full border px-2 py-0.5 text-[10px] transition-colors disabled:opacity-50',
                      e.enabled
                        ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/20'
                        : 'border-zinc-700 bg-zinc-900 text-zinc-400 hover:border-zinc-600',
                    )}
                  >
                    {e.enabled ? 'enabled' : 'disabled'}
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => setConfirmDelete(e)}
                    className="rounded p-1.5 text-zinc-500 transition-colors hover:bg-red-500/10 hover:text-red-300 disabled:opacity-50"
                    title="Delete exposure"
                  >
                    <Trash2 size={12} />
                  </button>
                </div>
              </div>
            )
          })}
        </div>
      ) : (
        <p className="mt-3 text-[11px] text-zinc-600">No additional exposures yet.</p>
      )}

      <div className="mt-4 rounded-lg border border-zinc-800/70 bg-zinc-950/40 p-3">
        <div className="mb-2 text-[10px] font-medium tracking-widest text-zinc-500 uppercase">Add exposure</div>
        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
          <div>
            <div className="mb-1 text-[10px] text-zinc-500">Kind</div>
            <select
              className={cardInput}
              value={kind}
              onChange={(e) => setKind(e.target.value === 'tls' ? 'tls' : 'port')}
            >
              <option value="port">Raw TCP / UDP port</option>
              <option value="tls">TLS on :443 (SNI + ALPN)</option>
            </select>
          </div>
          <div>
            <div className="mb-1 text-[10px] text-zinc-500">Name (optional)</div>
            <input
              className={cardInput}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={kind === 'tls' ? 'postgres tls' : 'dns'}
            />
          </div>
          <div>
            <div className="mb-1 text-[10px] text-zinc-500">Phone target port</div>
            <input
              className={cardInput}
              type="number"
              min={1}
              max={65535}
              value={targetPort}
              onChange={(e) => setTargetPort(e.target.value)}
              placeholder={`default (${item.port})`}
            />
          </div>
          {kind === 'port' ? (
            <>
              <div>
                <div className="mb-1 text-[10px] text-zinc-500">Protocol</div>
                <select
                  className={cardInput}
                  value={protocol}
                  onChange={(e) => setProtocol(e.target.value as 'tcp' | 'udp' | 'both')}
                >
                  <option value="tcp">TCP</option>
                  <option value="udp">UDP</option>
                  <option value="both">TCP + UDP</option>
                </select>
              </div>
              <div>
                <div className="mb-1 text-[10px] text-zinc-500">Public port (blank = auto)</div>
                <input
                  className={cardInput}
                  type="number"
                  min={1}
                  max={65535}
                  value={publicPort}
                  onChange={(e) => setPublicPort(e.target.value)}
                  placeholder="auto"
                />
              </div>
            </>
          ) : (
            <>
              <div>
                <div className="mb-1 text-[10px] text-zinc-500">ALPN</div>
                <input
                  className={cardInput}
                  value={alpn}
                  onChange={(e) => setAlpn(e.target.value)}
                  placeholder="postgresql / redis / dot / tg-tcp"
                  list="exposure-alpn-options"
                />
                <datalist id="exposure-alpn-options">
                  <option value="postgresql" />
                  <option value="redis" />
                  <option value="dot" />
                  <option value="tg-tcp" />
                </datalist>
              </div>
              <div>
                <div className="mb-1 text-[10px] text-zinc-500">TLS mode</div>
                <select
                  className={cardInput}
                  value={tlsMode}
                  onChange={(e) => setTlsMode(e.target.value === 'passthrough' ? 'passthrough' : 'terminate')}
                >
                  <option value="terminate">terminate (Caddy cert)</option>
                  <option value="passthrough">passthrough (backend cert)</option>
                </select>
              </div>
              <div>
                <div className="mb-1 text-[10px] text-zinc-500">Domain (blank = auto)</div>
                <input
                  className={cardInput}
                  value={domain}
                  onChange={(e) => setDomain(e.target.value)}
                  placeholder="db.example.com"
                />
              </div>
            </>
          )}
          <div>
            <div className="mb-1 text-[10px] text-zinc-500">Allowed IPs / CIDRs (optional)</div>
            <input
              className={cardInput}
              value={allowlist}
              onChange={(e) => setAllowlist(e.target.value)}
              placeholder="203.0.113.10, 10.0.0.0/8"
            />
          </div>
          <div className="flex items-end gap-2">
            <label className="inline-flex items-center gap-1.5 pb-1.5 text-[11px] text-zinc-400">
              <input
                type="checkbox"
                checked={enabled}
                onChange={(e) => setEnabled(e.target.checked)}
                className="accent-emerald-500"
              />
              enabled
            </label>
          </div>
        </div>

        {item.extraPorts && item.extraPorts.length > 0 ? (
          <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[10px] text-zinc-500">
            <span>Known ports:</span>
            <button
              type="button"
              onClick={() => setTargetPort(String(item.port))}
              className="rounded border border-zinc-800 bg-zinc-900/70 px-1.5 py-0.5 font-mono text-[10px] text-emerald-300/90 hover:border-emerald-500/40"
            >
              main :{item.port}
            </button>
            {item.extraPorts.map((ep) => (
              <button
                key={`${ep.port}-${ep.proto ?? ''}`}
                type="button"
                onClick={() => setTargetPort(String(ep.port))}
                className="rounded border border-zinc-800 bg-zinc-900/70 px-1.5 py-0.5 font-mono text-[10px] text-emerald-300/90 hover:border-emerald-500/40"
              >
                :{ep.port}
                {ep.label ? ` (${ep.label})` : ''}
              </button>
            ))}
          </div>
        ) : null}

        {kind === 'tls' && !tlsAvailable ? (
          <p className="mt-2 text-[10px] text-amber-300/90">
            TLS routes need tunnel-gate credentials (direct edge mode). Configure tunnel-client.json first.
          </p>
        ) : null}
        {localError ? <p className="mt-2 text-[10px] text-red-400">{localError}</p> : null}
        {create.isError ? <p className="mt-2 text-[10px] text-red-400">{String(create.error)}</p> : null}

        <div className="mt-3 flex justify-end">
          <Button size="sm" variant="primary" disabled={busy || (kind === 'tls' && !tlsAvailable)} onClick={submit}>
            {create.isPending ? <Spinner className="h-3 w-3 border-zinc-900/40 border-t-zinc-900" /> : <Plus size={12} />}
            Add exposure
          </Button>
        </div>
      </div>

      <ConfirmDialog
        open={!!confirmDelete}
        onClose={() => setConfirmDelete(null)}
        title="Delete this exposure?"
        description="The bridge listener is stopped, the public port lease is released and the tunnel route is removed."
        confirmLabel="Delete exposure"
        danger
        busy={remove.isPending}
        onConfirm={() => confirmDelete && remove.mutate(confirmDelete.id)}
      />
    </Card>
  )
}
