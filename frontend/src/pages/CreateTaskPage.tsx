import { ArrowLeft, Braces, CheckCircle2, Copy, LoaderCircle, RotateCcw, Sparkles } from 'lucide-react'
import { motion, useReducedMotion } from 'framer-motion'
import { useMemo, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { ApiError } from '../api/client'
import { useCreateTask } from '../api/tasks'
import { Button } from '../components/ui/Button'
import { Card } from '../components/ui/Card'
import { DashboardInput, DashboardSelect } from '../components/ui/FilterControl'
import {
  defaultTaskPreset,
  parseJSONPayload,
  prettyPayload,
  taskPresets,
  taskTypeDefinitions,
  validateCreationForm,
  validateTaskPayload,
  type CreationFormErrors,
} from '../lib/taskCreation'
import type { BuiltInTaskType } from '../types/api'

export function CreateTaskPage() {
  const reduced = useReducedMotion()
  const navigate = useNavigate()
  const mutation = useCreateTask()
  const [type, setType] = useState<BuiltInTaskType>(defaultTaskPreset.type)
  const [payloadText, setPayloadText] = useState(prettyPayload(defaultTaskPreset.payload))
  const [maxRetries, setMaxRetries] = useState(String(defaultTaskPreset.maxRetries))
  const [timeoutSeconds, setTimeoutSeconds] = useState(String(defaultTaskPreset.timeoutSeconds))
  const [activePreset, setActivePreset] = useState<string | null>(defaultTaskPreset.id)
  const [errors, setErrors] = useState<CreationFormErrors>({})
  const [serverError, setServerError] = useState<string | null>(null)
  const submitting = useRef(false)
  const typeRef = useRef<HTMLSelectElement>(null)
  const payloadRef = useRef<HTMLTextAreaElement>(null)
  const retriesRef = useRef<HTMLInputElement>(null)
  const timeoutRef = useRef<HTMLInputElement>(null)

  const definition = taskTypeDefinitions.find((item) => item.value === type)!
  const payloadState = useMemo(() => {
    const parsed = parseJSONPayload(payloadText)
    if (parsed.error || !parsed.payload) return { valid: false, message: parsed.error ?? 'Payload is invalid.' }
    const error = validateTaskPayload(type, parsed.payload)
    return error ? { valid: false, message: error } : { valid: true, message: 'Valid payload for this task type.' }
  }, [payloadText, type])

  const clearError = (field: keyof CreationFormErrors) => {
    setErrors((current) => ({ ...current, [field]: undefined }))
    setServerError(null)
    setActivePreset(null)
  }

  const applyPreset = (preset: (typeof taskPresets)[number]) => {
    setType(preset.type)
    setPayloadText(prettyPayload(preset.payload))
    setMaxRetries(String(preset.maxRetries))
    setTimeoutSeconds(String(preset.timeoutSeconds))
    setActivePreset(preset.id)
    setErrors({})
    setServerError(null)
  }

  const formatJSON = () => {
    const parsed = parseJSONPayload(payloadText)
    if (!parsed.payload) {
      setErrors((current) => ({ ...current, payload: parsed.error }))
      payloadRef.current?.focus()
      return
    }
    setPayloadText(prettyPayload(parsed.payload))
    setErrors((current) => ({ ...current, payload: undefined }))
  }

  const resetPayload = () => {
    setPayloadText(prettyPayload(definition.examplePayload))
    setErrors((current) => ({ ...current, payload: undefined }))
    setServerError(null)
    setActivePreset(null)
  }

  const copyJSON = async () => {
    try { await navigator.clipboard.writeText(payloadText) }
    catch { setServerError('Unable to copy the payload. Your form contents were not changed.') }
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (submitting.current) return
    const result = validateCreationForm({ type, payloadText, maxRetries, timeoutSeconds })
    setErrors(result.errors)
    setServerError(null)
    if (!result.request) {
      const target = result.errors.type ? typeRef.current : result.errors.payload ? payloadRef.current : result.errors.maxRetries ? retriesRef.current : timeoutRef.current
      target?.focus()
      return
    }
    submitting.current = true
    try {
      const created = await mutation.mutateAsync(result.request)
      navigate(`/tasks/${created.id}`, { state: { from: '/tasks', toast: 'Task created successfully.' } })
    } catch (error) {
      setServerError(error instanceof ApiError ? error.message : 'Task creation failed. Please try again.')
    } finally {
      submitting.current = false
    }
  }

  return (
    <motion.div initial={reduced ? false : { opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} className="space-y-6">
      <header>
        <Link to="/tasks" className="inline-flex items-center gap-1.5 rounded text-xs text-[var(--text-muted)] hover:text-white"><ArrowLeft className="size-3.5" aria-hidden />Back to Tasks</Link>
        <p className="mt-5 text-xs font-semibold uppercase tracking-[.18em] text-[var(--accent)]">Task submission</p>
        <h2 className="mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">Create Task</h2>
        <p className="mt-2 max-w-2xl text-sm text-[var(--text-muted)]">Configure a built-in task, submit it to the asynchronous queue, and follow execution from Task Detail.</p>
      </header>

      <form onSubmit={(event) => void submit(event)} noValidate className="grid min-w-0 gap-6 xl:grid-cols-[minmax(0,1.45fr)_minmax(18rem,.65fr)] xl:items-start">
        <Card whileHover={undefined} className="min-w-0 space-y-6">
          <section aria-labelledby="task-configuration-heading">
            <h3 id="task-configuration-heading" className="font-medium">Task configuration</h3>
            <p className="mt-1 text-xs text-[var(--text-muted)]">Fields match the existing POST /api/tasks contract.</p>
            <div className="mt-5 space-y-5">
              <FormField label="Task type" htmlFor="task-type" helper={definition.description} error={errors.type}>
                <DashboardSelect ref={typeRef} id="task-type" value={type} aria-invalid={Boolean(errors.type)} aria-describedby="task-type-help task-type-error" onChange={(event) => { setType(event.target.value as BuiltInTaskType); clearError('type'); setErrors((current) => ({ ...current, payload: undefined })) }}>
                  {taskTypeDefinitions.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
                </DashboardSelect>
              </FormField>

              <div>
                <div className="flex flex-wrap items-end justify-between gap-3">
                  <div><label htmlFor="task-payload" className="text-sm font-medium">Payload</label><p id="task-payload-help" className="mt-1 text-xs text-[var(--text-muted)]">A JSON object. Additional fields are preserved and sent unchanged.</p></div>
                  <div className="flex flex-wrap gap-2"><Button type="button" onClick={formatJSON}><Braces className="size-4" aria-hidden />Format JSON</Button><Button type="button" onClick={resetPayload}><RotateCcw className="size-4" aria-hidden />Reset payload</Button><Button type="button" onClick={() => void copyJSON()}><Copy className="size-4" aria-hidden />Copy JSON</Button></div>
                </div>
                <textarea ref={payloadRef} id="task-payload" value={payloadText} spellCheck={false} rows={12} aria-invalid={Boolean(errors.payload)} aria-describedby="task-payload-help task-payload-status task-payload-error" onChange={(event) => { setPayloadText(event.target.value); clearError('payload') }} className={`mt-3 w-full resize-y rounded-xl border bg-black/25 p-4 font-mono text-sm leading-6 text-slate-200 outline-none transition placeholder:text-slate-600 focus:shadow-[0_0_0_3px_var(--accent-soft)] ${errors.payload ? 'border-red-400/60 focus:border-red-300' : 'border-[var(--border)] focus:border-[var(--accent)]'}`} />
                <p id="task-payload-status" role="status" className={`mt-2 flex items-center gap-1.5 text-xs ${payloadState.valid ? 'text-emerald-300' : 'text-amber-200'}`}><CheckCircle2 className="size-3.5" aria-hidden />{payloadState.message}</p>
                {errors.payload && <p id="task-payload-error" role="alert" className="mt-1 text-xs text-red-300">{errors.payload}</p>}
              </div>

              <div className="grid gap-5 sm:grid-cols-2">
                <FormField label="Maximum retries" htmlFor="max-retries" helper={`Additional attempts after the first. Current total: ${/^\d+$/.test(maxRetries) ? Number(maxRetries) + 1 : '—'}.`} error={errors.maxRetries}>
                  <DashboardInput ref={retriesRef} id="max-retries" type="number" inputMode="numeric" min={0} max={10} step={1} value={maxRetries} aria-invalid={Boolean(errors.maxRetries)} aria-describedby="max-retries-help max-retries-error" onChange={(event) => { setMaxRetries(event.target.value); clearError('maxRetries') }} />
                </FormField>
                <FormField label="Timeout seconds" htmlFor="timeout-seconds" helper="Applies independently to each execution attempt (1–3600 seconds)." error={errors.timeoutSeconds}>
                  <DashboardInput ref={timeoutRef} id="timeout-seconds" type="number" inputMode="numeric" min={1} max={3600} step={1} value={timeoutSeconds} aria-invalid={Boolean(errors.timeoutSeconds)} aria-describedby="timeout-seconds-help timeout-seconds-error" onChange={(event) => { setTimeoutSeconds(event.target.value); clearError('timeoutSeconds') }} />
                </FormField>
              </div>
            </div>
          </section>

          {serverError && <div role="alert" className="rounded-lg border border-red-400/20 bg-red-400/[.06] px-4 py-3 text-sm text-red-100"><p className="font-medium">Task was not created</p><p className="mt-1 text-xs text-red-200">{serverError}</p></div>}

          <div className="flex flex-col-reverse justify-between gap-3 border-t border-[var(--border)] pt-5 sm:flex-row sm:items-center">
            <Button type="button" onClick={() => navigate('/tasks')}>Return to Tasks</Button>
            <Button type="submit" disabled={mutation.isPending} aria-describedby="submit-status" className="border-[var(--accent)]/50 bg-[var(--accent)]/15 text-white shadow-[var(--glow)] hover:bg-[var(--accent)]/25">
              {mutation.isPending ? <LoaderCircle className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : <Sparkles className="size-4" aria-hidden />}
              {mutation.isPending ? 'Creating task…' : 'Create Task'}
            </Button>
            <span id="submit-status" className="sr-only" aria-live="polite">{mutation.isPending ? 'Task submission in progress' : ''}</span>
          </div>
        </Card>

        <aside className="space-y-6 xl:sticky xl:top-22">
          <Card whileHover={undefined}>
            <h3 className="font-medium">Preset templates</h3>
            <p className="mt-1 text-xs text-[var(--text-muted)]">Select a template to populate the form. Nothing is submitted automatically.</p>
            <div className="mt-4 space-y-2">
              {taskPresets.map((preset) => <button key={preset.id} type="button" aria-pressed={activePreset === preset.id} onClick={() => applyPreset(preset)} className={`w-full rounded-lg border p-3 text-left transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)] ${activePreset === preset.id ? 'border-[var(--accent)]/50 bg-[var(--accent-soft)]' : 'border-[var(--border)] bg-white/[.018] hover:border-[var(--border-strong)] hover:bg-white/[.035]'}`}><span className="flex items-center justify-between gap-3"><span className="text-sm font-medium">{preset.name}</span>{activePreset === preset.id && <span className="text-[10px] font-semibold uppercase tracking-wide text-[var(--accent)]">Selected</span>}</span><span className="mt-1 block text-xs leading-5 text-[var(--text-muted)]">{preset.description}</span></button>)}
            </div>
          </Card>

          <Card whileHover={undefined}>
            <h3 className="font-medium">Submission summary</h3>
            <dl className="mt-4 grid grid-cols-2 gap-4 text-xs"><Summary label="Type" value={definition.label} /><Summary label="Retries" value={maxRetries || '—'} /><Summary label="Possible attempts" value={/^\d+$/.test(maxRetries) ? String(Number(maxRetries) + 1) : '—'} /><Summary label="Per-attempt timeout" value={timeoutSeconds ? `${timeoutSeconds}s` : '—'} /><Summary label="Payload" value={payloadState.valid ? 'Valid' : 'Needs attention'} /></dl>
          </Card>
        </aside>
      </form>
    </motion.div>
  )
}

function FormField({ label, htmlFor, helper, error, children }: { label: string; htmlFor: string; helper: string; error?: string; children: React.ReactNode }) {
  return <div><label htmlFor={htmlFor} className="text-sm font-medium">{label}</label><div className="mt-2">{children}</div><p id={`${htmlFor}-help`} className="mt-1.5 text-xs text-[var(--text-muted)]">{helper}</p>{error && <p id={`${htmlFor}-error`} role="alert" className="mt-1 text-xs text-red-300">{error}</p>}</div>
}
function Summary({ label, value }: { label: string; value: string }) { return <div><dt className="text-[var(--text-muted)]">{label}</dt><dd className="mt-1 font-medium text-[var(--text)]">{value}</dd></div> }

export default CreateTaskPage
