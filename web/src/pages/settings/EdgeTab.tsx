import { useQuery } from '@tanstack/react-query'
import { Cloud } from 'lucide-react'
import TunnelCard from '../../components/TunnelCard'
import { Card, KeyValue } from '../../components/ui'
import { sectionLabelClass } from './shared'

interface EdgeStatus {
  mode?: string
  publicUrl: string
  panelHost: string
  baseDomain: string
  trustCfIp?: boolean
  ownerPrefix?: boolean
  appPorts: string
  bridgePorts: string
  relayPorts: string
  publicTcpPorts?: string
  publicUdpPorts?: string
  addr: string
}

export default function EdgeTab() {
  const status = useQuery<EdgeStatus>({
    queryKey: ['edge-status'],
    queryFn: async () => {
      const r = await fetch('/api/edge/status', { credentials: 'include' })
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    },
  })

  return (
    <div className="space-y-4">
      <TunnelCard />

      {status.data ? (
        <Card className="p-4">
          <div className={sectionLabelClass}>Active routing and ports</div>
          <div className="mt-3 grid gap-x-8 sm:grid-cols-2">
            <KeyValue label="Edge mode"><span className="font-mono">{status.data.mode || 'cloudflare'}</span></KeyValue>
            <KeyValue label="Public URL"><span className="font-mono">{status.data.publicUrl || 'local only'}</span></KeyValue>
            <KeyValue label="Panel host"><span className="font-mono">{status.data.panelHost || '—'}</span></KeyValue>
            <KeyValue label="Base domain"><span className="font-mono">{status.data.baseDomain || '—'}</span></KeyValue>
            <KeyValue label="Owner prefix"><span className="font-mono">{status.data.ownerPrefix ? 'enabled' : 'disabled'}</span></KeyValue>
            <KeyValue label="Trust CF IP header"><span className="font-mono">{status.data.trustCfIp ? 'enabled' : 'disabled'}</span></KeyValue>
            <KeyValue label="Listen address"><span className="font-mono">{status.data.addr || '—'}</span></KeyValue>
            <KeyValue label="App ports"><span className="font-mono">{status.data.appPorts}</span></KeyValue>
            <KeyValue label="Bridge ports"><span className="font-mono">{status.data.bridgePorts}</span></KeyValue>
            <KeyValue label="Relay ports"><span className="font-mono">{status.data.relayPorts}</span></KeyValue>
            {status.data.publicTcpPorts ? (
              <KeyValue label="Public TCP ports"><span className="font-mono">{status.data.publicTcpPorts}</span></KeyValue>
            ) : null}
            {status.data.publicUdpPorts ? (
              <KeyValue label="Public UDP ports"><span className="font-mono">{status.data.publicUdpPorts}</span></KeyValue>
            ) : null}
          </div>
        </Card>
      ) : null}

      <Card className="p-4">
        <div className={sectionLabelClass}>
          <Cloud size={12} /> Edge and DNS
        </div>
        {status.data?.mode === 'direct' ? (
          <div className="mt-3 space-y-2 text-[11px] leading-relaxed text-zinc-400">
            <p>
              Direct edge mode terminates wildcard TLS in Caddy using DNS-01 and proxies HTTP/WebSocket traffic straight
              to <span className="font-mono">phleetd</span>. Raw TCP databases use opt-in ports in{' '}
              <span className="font-mono">{status.data.bridgePorts}</span>; project TCP forwards use{' '}
              <span className="font-mono">{status.data.publicTcpPorts}</span>.
            </p>
            <pre className="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-[10px] text-zinc-400 ring-1 ring-zinc-800">
{`# DNS-only (gray cloud) A records:
#   ${status.data.baseDomain || 'example.com'}     -> <OCI Reserved IPv4>
#   *.${status.data.baseDomain || 'example.com'}   -> <OCI Reserved IPv4>
#
# Subdomains (owner-scoped, single-level wildcard):
#   panel:    ${status.data.panelHost || 'example.com'}
#   project:  <owner>-<slug>.${status.data.baseDomain || 'example.com'}
#   service:  svc-<owner>-<slug>.${status.data.baseDomain || 'example.com'}
#   storage:  s3-<owner>-<slug>.${status.data.baseDomain || 'example.com'}
#   database: db-<owner>-<slug>.${status.data.baseDomain || 'example.com'}:<bridgePort>`}
            </pre>
          </div>
        ) : (
          <div className="mt-3 space-y-2 text-[11px] leading-relaxed text-zinc-400">
            <p>
              phleet routes every project by hostname. One wildcard record and one catch-all tunnel rule cover the whole
              fleet forever — add as many projects as you want without touching Cloudflare again.
            </p>
            <pre className="overflow-x-auto rounded-lg bg-zinc-950 p-3 font-mono text-[10px] text-zinc-400 ring-1 ring-zinc-800">
{`phleet setup-cloudflare -domain example.com
# optional: -panel-host @ (apex) or -panel-host panel (panel.example.com)

# creates, once:
#   CNAME fleet.example.com   -> <tunnel>.cfargotunnel.com  (or your -panel-host)
#   CNAME *.example.com       -> <tunnel>.cfargotunnel.com
#   tunnel ingress: panel + * -> http://127.0.0.1:8080`}
            </pre>
            <p className="text-zinc-500">
              Project URLs use first-level subdomains (<span className="font-mono">api.example.com</span>) because
              Cloudflare's free Universal SSL covers <span className="font-mono">*.example.com</span> but not{' '}
              <span className="font-mono">*.apps.example.com</span>.
            </p>
          </div>
        )}
      </Card>
    </div>
  )
}
