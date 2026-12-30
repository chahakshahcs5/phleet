import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight, FilePlus2, RotateCw, Save, Trash2, Undo2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { api } from '../api'
import { envToString, parseEnv } from '../lib/env'
import { Badge, Button, Card, Spinner, cn } from './ui'
import type { ConfigField, WorkloadConfig, WorkloadConfigView } from '../types'

const label = 'text-[10px] font-medium tracking-widest text-zinc-500 uppercase'
const input =
  'h-9 w-full rounded-lg border border-zinc-800 bg-zinc-950/70 px-3 text-xs text-zinc-200 outline-none placeholder:text-zinc-600 focus:border-emerald-400/40'
const monoInput =
  'w-full rounded-lg border border-zinc-800 bg-zinc-950/70 px-3 py-2 font-mono text-[11px] text-zinc-200 outline-none placeholder:text-zinc-600 focus:border-emerald-400/40'

function defaultActiveFile(view: WorkloadConfigView): string {
  if (view.schemaFiles?.length) return view.schemaFiles[0].path
  const rendered = view.preview?.files ?? []
  if (rendered.length) return rendered[0].path
  const overrides = Object.keys(view.config.files ?? {})
  return overrides[0] ?? ''
}

function fieldDefault(field: ConfigField): string | number | boolean | undefined {
  return field.default
}

export function ConfigPanel({
  scope,
  id,
  invalidateKeys,
}: {
  scope: 'addon' | 'service' | 'project'
  id: string
  invalidateKeys: string[][]
}) {
  const qc = useQueryClient()
  const isProject = scope === 'project'
  const query = useQuery({
    queryKey: ['workload-config', scope, id],
    queryFn: () =>
      scope === 'addon' ? api.addonConfig(id) : scope === 'service' ? api.serviceConfig(id) : api.projectConfig(id),
    enabled: !!id,
  })
  const view = query.data?.config

  const [optionsDraft, setOptionsDraft] = useState<Record<string, unknown>>({})
  const [envText, setEnvText] = useState('')
  const [fileOverrides, setFileOverrides] = useState<Record<string, string>>({})
  const [command, setCommand] = useState('')
  const [activeFile, setActiveFile] = useState('')
  const [newFilePath, setNewFilePath] = useState('')
  const [showAdvanced, setShowAdvanced] = useState(false)
  const [showPreview, setShowPreview] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')

  useEffect(() => {
    if (!view) return
    setOptionsDraft({ ...(view.config.options ?? {}) })
    setEnvText(envToString(view.config.env))
    setFileOverrides({ ...(view.config.files ?? {}) })
    setCommand(view.config.command ?? '')
    setActiveFile(defaultActiveFile(view))
    setNewFilePath('')
  }, [view?.resourceId, view?.engine, JSON.stringify(view?.config ?? {}), JSON.stringify(view?.preview ?? {})])

  const schema = view?.schema ?? []
  const basicFields = schema.filter((f) => !f.advanced)
  const advancedFields = schema.filter((f) => f.advanced)

  const schemaPaths = useMemo(() => new Set((view?.schemaFiles ?? []).map((f) => f.path)), [view?.schemaFiles])
  const allFilePaths = useMemo(() => {
    const paths = new Set<string>()
    for (const f of view?.schemaFiles ?? []) paths.add(f.path)
    for (const f of view?.preview?.files ?? []) paths.add(f.path)
    for (const p of Object.keys(fileOverrides)) paths.add(p)
    return Array.from(paths).sort()
  }, [view?.schemaFiles, view?.preview?.files, fileOverrides])

  const previewFilesByPath = useMemo(() => {
    const map: Record<string, { content: string; mode?: string; overridden?: boolean }> = {}
    for (const f of view?.preview?.files ?? []) map[f.path] = f
    return map
  }, [view?.preview?.files])

  const activeDef = (view?.schemaFiles ?? []).find((f) => f.path === activeFile)
  const activeContent =
    activeFile in fileOverrides ? fileOverrides[activeFile] : previewFilesByPath[activeFile]?.content ?? activeDef?.template ?? ''
  const activeOverridden = activeFile in fileOverrides

  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ['workload-config', scope, id] })
    for (const key of invalidateKeys) qc.invalidateQueries({ queryKey: key })
  }

  const buildConfig = (): WorkloadConfig => {
    const cfg: WorkloadConfig = {}
    const opts: Record<string, unknown> = {}
    for (const field of schema) {
      if (!(field.key in optionsDraft)) continue
      const raw = optionsDraft[field.key]
      if (field.type === 'int') {
        if (raw === '' || raw === null || raw === undefined) continue
        const n = Number(raw)
        if (!Number.isInteger(n)) throw new Error(`${field.label || field.key} must be a whole number`)
        opts[field.key] = n
      } else if (field.type === 'bool') {
        opts[field.key] = !!raw
      } else {
        opts[field.key] = raw === null || raw === undefined ? '' : String(raw)
      }
    }
    if (Object.keys(opts).length) cfg.options = opts
    const env = parseEnv(envText)
    if (Object.keys(env).length) cfg.env = env
    if (Object.keys(fileOverrides).length) cfg.files = { ...fileOverrides }
    if (command.trim()) cfg.command = command
    return cfg
  }

  const save = useMutation({
    mutationFn: (cfg: WorkloadConfig) =>
      scope === 'addon'
        ? api.saveAddonConfig(id, cfg)
        : scope === 'service'
          ? api.saveServiceConfig(id, cfg)
          : api.saveProjectConfig(id, cfg),
    onSuccess: () => {
      setError('')
      setNotice('Configuration saved.')
      invalidate()
    },
    onError: (e) => {
      setNotice('')
      setError(String((e as Error)?.message || e))
    },
  })

  const apply = useMutation({
    mutationFn: (cfg: WorkloadConfig) =>
      scope === 'addon' ? api.applyAddonConfig(id, cfg) : api.applyServiceConfig(id, cfg),
    onSuccess: (res) => {
      setError('')
      setNotice(res.applied ? 'Configuration applied and the process restarted.' : 'Configuration saved (this engine has no running process).')
      invalidate()
    },
    onError: (e) => {
      setNotice('')
      setError(String((e as Error)?.message || e))
    },
  })

  if (query.isLoading) {
    return (
      <Card className="p-6">
        <div className="flex items-center gap-2 text-xs text-zinc-500">
          <Spinner className="h-3.5 w-3.5" /> Loading configuration schema…
        </div>
      </Card>
    )
  }
  if (query.isError || !view) {
    return (
      <Card className="p-4 text-xs text-red-400">
        {String((query.error as Error)?.message || 'Configuration is unavailable for this workload.')}
      </Card>
    )
  }

  const busy = save.isPending || apply.isPending
  const setField = (key: string, value: unknown) => {
    setOptionsDraft((prev) => ({ ...prev, [key]: value }))
  }
  const resetField = (field: ConfigField) => {
    setOptionsDraft((prev) => {
      const next = { ...prev }
      delete next[field.key]
      return next
    })
  }
  const run = (action: 'save' | 'apply') => {
    setNotice('')
    setError('')
    let cfg: WorkloadConfig
    try {
      cfg = buildConfig()
    } catch (e) {
      setError(String((e as Error)?.message || e))
      return
    }
    if (action === 'save') save.mutate(cfg)
    else apply.mutate(cfg)
  }

  return (
    <div className="space-y-4">
      <Card className="p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <div className={label}>Runtime configuration</div>
              <Badge tone="info">{view.engineName || view.engine}</Badge>
              {view.online ? <Badge tone="good">phone online</Badge> : <Badge tone="neutral">phone offline</Badge>}
            </div>
            <p className="mt-1 max-w-3xl text-[11px] leading-relaxed text-zinc-500">
              {isProject
                ? 'Environment and managed config files are validated, stored encrypted and rendered for each placement when a new release is deployed. Save, then Deploy the project to apply them.'
                : 'Structured options, environment and managed files are validated, stored encrypted and rendered with the same plan the agent executes. Apply writes the files atomically, restarts the process and rolls back if the health check fails.'}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" disabled={busy} onClick={() => run('save')}>
              {save.isPending ? <Spinner className="h-3 w-3" /> : <Save size={12} />} Save
            </Button>
            {isProject ? (
              <span className="text-[10px] text-zinc-500">Applied on the next Deploy</span>
            ) : (
              <Button
                size="sm"
                variant="primary"
                disabled={busy || !view.canApply}
                title={!view.canApply ? (view.online ? 'This engine has no supervised process to restart' : 'The phone is offline') : undefined}
                onClick={() => run('apply')}
              >
                {apply.isPending ? <Spinner className="h-3 w-3 border-zinc-900/40 border-t-zinc-900" /> : <RotateCw size={12} />}
                Apply &amp; restart
              </Button>
            )}
          </div>
        </div>
        {view.previewError ? (
          <div className="mt-3 rounded-lg border border-amber-900/40 bg-amber-500/5 px-3 py-2 text-[11px] text-amber-300">
            Stored configuration has an issue: {view.previewError}
          </div>
        ) : null}
        {notice ? <div className="mt-3 rounded-lg border border-emerald-900/40 bg-emerald-500/5 px-3 py-2 text-[11px] text-emerald-300">{notice}</div> : null}
        {error ? <div className="mt-3 rounded-lg border border-red-900/40 bg-red-500/5 px-3 py-2 text-[11px] text-red-300">{error}</div> : null}
      </Card>

      {schema.length > 0 ? (
        <Card className="p-4">
          <div className={label}>Options</div>
          {basicFields.length === 0 ? <p className="mt-2 text-[11px] text-zinc-600">No basic options; check the advanced section.</p> : null}
          <div className="mt-3 grid gap-3 sm:grid-cols-2">
            {basicFields.map((field) => (
              <FieldControl
                key={field.key}
                field={field}
                value={field.key in optionsDraft ? optionsDraft[field.key] : fieldDefault(field)}
                dirty={field.key in optionsDraft}
                onChange={(v) => setField(field.key, v)}
                onReset={() => resetField(field)}
              />
            ))}
          </div>
          {advancedFields.length > 0 ? (
            <div className="mt-4">
              <button
                type="button"
                onClick={() => setShowAdvanced((v) => !v)}
                className="inline-flex items-center gap-1.5 text-[11px] text-zinc-400 hover:text-zinc-200"
              >
                {showAdvanced ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
                Advanced options ({advancedFields.length})
              </button>
              {showAdvanced ? (
                <div className="mt-3 grid gap-3 sm:grid-cols-2">
                  {advancedFields.map((field) => (
                    <FieldControl
                      key={field.key}
                      field={field}
                      value={field.key in optionsDraft ? optionsDraft[field.key] : fieldDefault(field)}
                      dirty={field.key in optionsDraft}
                      onChange={(v) => setField(field.key, v)}
                      onReset={() => resetField(field)}
                    />
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
        </Card>
      ) : null}

      <Card className="p-4">
        <div className="flex items-center justify-between gap-2">
          <div className={label}>Environment</div>
          <span className="text-[10px] text-zinc-600">process environment — one KEY=VALUE per line</span>
        </div>
        <textarea
          className={`${monoInput} mt-2 min-h-[90px]`}
          value={envText}
          onChange={(e) => setEnvText(e.target.value)}
          placeholder="NODE_ENV=production&#10;EXTRA_FLAG=1"
          spellCheck={false}
        />
      </Card>

      <Card className="p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className={label}>Configuration files</div>
            <p className="mt-1 text-[10px] text-zinc-600">
              {isProject
                ? 'Files are written into the release directory (project root) before build/start.'
                : 'Files are written under the workload data directory.'}{' '}
              Variables like <span className="font-mono">&lt;% .Port %&gt;</span>,{' '}
              <span className="font-mono">&lt;% .DataDir %&gt;</span>, <span className="font-mono">&lt;% .Env.KEY %&gt;</span> are rendered
              {isProject ? ' for each placement on deploy.' : ' on apply.'}
            </p>
          </div>
          {activeFile && activeOverridden ? (
            <Badge tone="warn">customised</Badge>
          ) : activeFile ? (
            <Badge tone="neutral">from template</Badge>
          ) : null}
        </div>

        {allFilePaths.length > 0 ? (
          <>
            <div className="mt-3 flex flex-wrap items-center gap-1.5">
              {allFilePaths.map((path) => (
                <button
                  key={path}
                  type="button"
                  onClick={() => setActiveFile(path)}
                  className={cn(
                    'rounded-md border px-2 py-1 font-mono text-[10px] transition-colors',
                    path === activeFile
                      ? 'border-emerald-500/50 bg-emerald-500/10 text-emerald-200'
                      : 'border-zinc-800 bg-zinc-900/50 text-zinc-400 hover:border-zinc-700 hover:text-zinc-200',
                  )}
                >
                  {path}
                  {path in fileOverrides ? <span className="ml-1 text-amber-300">*</span> : null}
                </button>
              ))}
            </div>
            {activeFile ? (
              <div className="mt-3">
                {activeDef?.description ? <p className="mb-2 text-[10px] text-zinc-500">{activeDef.description}</p> : null}
                <textarea
                  className={`${monoInput} min-h-[260px]`}
                  value={activeContent}
                  onChange={(e) => setFileOverrides((prev) => ({ ...prev, [activeFile]: e.target.value }))}
                  spellCheck={false}
                />
                <div className="mt-2 flex flex-wrap items-center gap-2">
                  {activeOverridden ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setFileOverrides((prev) => {
                          const next = { ...prev }
                          delete next[activeFile]
                          return next
                        })
                        if (!schemaPaths.has(activeFile)) {
                          const remaining = allFilePaths.filter((p) => p !== activeFile)
                          setActiveFile(remaining[0] ?? '')
                        }
                      }}
                    >
                      <Undo2 size={12} /> Reset to default template
                    </Button>
                  ) : null}
                  {!schemaPaths.has(activeFile) ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setFileOverrides((prev) => {
                          const next = { ...prev }
                          delete next[activeFile]
                          return next
                        })
                        const remaining = allFilePaths.filter((p) => p !== activeFile)
                        setActiveFile(remaining[0] ?? '')
                      }}
                    >
                      <Trash2 size={12} /> Remove file
                    </Button>
                  ) : null}
                </div>
              </div>
            ) : null}
          </>
        ) : (
          <p className="mt-3 text-[11px] text-zinc-600">This engine has no managed config files yet. You can still add one below.</p>
        )}

        <div className="mt-3 flex flex-wrap items-center gap-2">
          <input
            className={`${input} max-w-xs font-mono`}
            value={newFilePath}
            onChange={(e) => setNewFilePath(e.target.value)}
            placeholder="custom.conf"
          />
          <Button
            size="sm"
            variant="ghost"
            disabled={!newFilePath.trim()}
            onClick={() => {
              const p = newFilePath.trim().replace(/^\/+/, '')
              if (!p) return
              setFileOverrides((prev) => (p in prev ? prev : { ...prev, [p]: '' }))
              setActiveFile(p)
              setNewFilePath('')
            }}
          >
            <FilePlus2 size={12} /> Add file
          </Button>
        </div>
      </Card>

      {view.canOverrideCommand ? (
        <Card className="p-4">
          <div className={label}>Command override (admin)</div>
          <p className="mt-1 text-[10px] leading-relaxed text-zinc-600">
            Leave blank to use the engine's default start command. The same template variables are available. This is an
            escape hatch: applying an invalid command will fail the health check and roll back.
          </p>
          <textarea
            className={`${monoInput} mt-2 min-h-[70px]`}
            value={command}
            onChange={(e) => setCommand(e.target.value)}
            placeholder="e.g. exec myservice --port <% .Port %> --config <% .DataDir %>/config.yml"
            spellCheck={false}
          />
        </Card>
      ) : null}

      <Card className="p-4">
        <button
          type="button"
          onClick={() => setShowPreview((v) => !v)}
          className="inline-flex items-center gap-1.5 text-[10px] font-medium tracking-widest text-zinc-500 uppercase hover:text-zinc-300"
        >
          {showPreview ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
          Resolved preview (last saved)
        </button>
        {showPreview ? (
          <div className="mt-3 space-y-3">
            <div>
              <div className="mb-1 text-[10px] text-zinc-500">Start command</div>
              <pre className="overflow-auto rounded-lg bg-zinc-950 p-3 font-mono text-[11px] whitespace-pre-wrap text-zinc-300 ring-1 ring-zinc-800">
                {view.preview.command || '(no start command — static or embedded)'}
              </pre>
            </div>
            {view.preview.env && Object.keys(view.preview.env).length > 0 ? (
              <div>
                <div className="mb-1 text-[10px] text-zinc-500">Rendered environment</div>
                <pre className="overflow-auto rounded-lg bg-zinc-950 p-3 font-mono text-[11px] whitespace-pre-wrap text-zinc-300 ring-1 ring-zinc-800">
                  {Object.entries(view.preview.env)
                    .map(([k, v]) => `${k}=${v}`)
                    .join('\n')}
                </pre>
              </div>
            ) : null}
            {Object.keys(view.effectiveOptions ?? {}).length > 0 ? (
              <div>
                <div className="mb-1 text-[10px] text-zinc-500">Effective options</div>
                <pre className="overflow-auto rounded-lg bg-zinc-950 p-3 font-mono text-[11px] whitespace-pre-wrap text-zinc-300 ring-1 ring-zinc-800">
                  {JSON.stringify(view.effectiveOptions, null, 2)}
                </pre>
              </div>
            ) : null}
            <div className="text-[10px] text-zinc-600">
              {(view.preview.files ?? []).length} managed file(s): {(view.preview.files ?? []).map((f) => f.path).join(', ') || 'none'}
            </div>
          </div>
        ) : null}
      </Card>
    </div>
  )
}

function FieldControl({
  field,
  value,
  dirty,
  onChange,
  onReset,
}: {
  field: ConfigField
  value: unknown
  dirty: boolean
  onChange: (value: unknown) => void
  onReset: () => void
}) {
  const inputId = `cfg-${field.key}`
  const stringValue = value === undefined || value === null ? '' : String(value)
  const isBool = field.type === 'bool'
  const boolValue = typeof value === 'boolean' ? value : stringValue === 'true'
  return (
    <div>
      <div className="mb-1 flex items-center justify-between gap-2">
        <label htmlFor={inputId} className="flex items-center gap-1.5 text-[11px] text-zinc-300">
          {field.label || field.key}
          {field.required ? <span className="text-red-400">*</span> : null}
        </label>
        {dirty ? (
          <button type="button" onClick={onReset} className="text-[10px] text-zinc-500 hover:text-zinc-300">
            reset
          </button>
        ) : (
          <span className="text-[10px] text-zinc-600">default</span>
        )}
      </div>
      {field.type === 'bool' ? (
        <button
          id={inputId}
          type="button"
          role="switch"
          aria-checked={boolValue}
          onClick={() => onChange(!boolValue)}
          className={cn(
            'inline-flex h-7 items-center gap-2 rounded-full border px-2.5 text-[11px] transition-colors',
            boolValue
              ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
              : 'border-zinc-700 bg-zinc-900 text-zinc-400 hover:border-zinc-600',
          )}
        >
          <span className={cn('inline-block h-2 w-2 rounded-full', boolValue ? 'bg-emerald-400' : 'bg-zinc-600')} />
          {boolValue ? 'true' : 'false'}
        </button>
      ) : field.type === 'select' ? (
        <select id={inputId} className={input} value={stringValue} onChange={(e) => onChange(e.target.value)}>
          {!field.required && field.default === undefined ? <option value="">(default)</option> : null}
          {(field.options ?? []).map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label || opt.value}
            </option>
          ))}
        </select>
      ) : field.type === 'text' || field.type === 'secret' ? (
        field.type === 'secret' ? (
          <input
            id={inputId}
            type="password"
            className={input}
            value={stringValue}
            onChange={(e) => onChange(e.target.value)}
            placeholder={field.placeholder}
            autoComplete="off"
          />
        ) : (
          <textarea
            id={inputId}
            className={`${monoInput} min-h-[70px]`}
            value={stringValue}
            onChange={(e) => onChange(e.target.value)}
            placeholder={field.placeholder}
            spellCheck={false}
          />
        )
      ) : (
        <input
          id={inputId}
          type={field.type === 'int' ? 'number' : 'text'}
          min={field.min}
          max={field.max}
          className={input}
          value={stringValue}
          onChange={(e) => onChange(field.type === 'int' ? e.target.value : e.target.value)}
          placeholder={field.placeholder}
        />
      )}
      {field.description ? <p className="mt-1 text-[10px] leading-relaxed text-zinc-600">{field.description}</p> : null}
    </div>
  )
}
