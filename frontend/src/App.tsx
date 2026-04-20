import React, { useState, useEffect, useCallback } from 'react';
import {
  Zap, Clock, CheckCircle2, XCircle, Skull, RefreshCw,
  PlusCircle, Activity, CalendarClock, BarChart2, Inbox
} from 'lucide-react';
import { formatDistanceToNow, format } from 'date-fns';

// ─── Types ───────────────────────────────────────────────────────
type JobState = 'queued' | 'in_progress' | 'completed' | 'failed' | 'dead';
type JobKind  = 'async' | 'scheduled';

interface Job {
  id:              string;
  type:            string;
  kind:            JobKind;
  payload:         string;
  status:          JobState;
  idempotency_key?: string;
  created_at:      string;
  scheduled_at:    string;
  run_at:          string;
  retries:         number;
  max_retries:     number;
  last_error?:     string;
}

interface Counter {
  name:       string;
  value:      number;
  updated_at: string;
}

// ─── Constants ───────────────────────────────────────────────────
const API = '/api';

const JOB_TYPES = ['email:send', 'counter:increment', 'report:generate'] as const;

const DEFAULT_PAYLOADS: Record<string, string> = {
  'email:send':       '{"recipients":["alice@example.com","bob@example.com"],"subject":"Hello","body":"Welcome!"}',
  'counter:increment':'{"counter":"page_views","by":1}',
  'report:generate':  '{"type":"sales","from":"2024-01-01","to":"2024-12-31"}',
};

// ─── Helpers ─────────────────────────────────────────────────────
function statusIcon(s: JobState, size = 13) {
  const cls = s === 'in_progress' ? 'spin' : '';
  switch (s) {
    case 'queued':      return <Clock size={size} />;
    case 'in_progress': return <RefreshCw size={size} className={cls} />;
    case 'completed':   return <CheckCircle2 size={size} />;
    case 'failed':      return <XCircle size={size} />;
    case 'dead':        return <Skull size={size} />;
  }
}

function kindIcon(k: JobKind, size = 12) {
  return k === 'scheduled' ? <CalendarClock size={size} /> : <Zap size={size} />;
}

function ago(ts: string) {
  try { return formatDistanceToNow(new Date(ts)) + ' ago'; }
  catch { return '—'; }
}

// ─── App ─────────────────────────────────────────────────────────
export default function App() {
  const [jobs,              setJobs]              = useState<Job[]>([]);
  const [counters,          setCounters]          = useState<Counter[]>([]);
  const [registeredWorkers, setRegisteredWorkers] = useState<string[]>([]);
  const [loading,           setLoading]           = useState(true);

  // filters
  const [fStatus, setFStatus] = useState('');
  const [fKind,   setFKind]   = useState('');

  // form
  const [fType,     setFType]     = useState<string>('email:send');
  const [fKindVal,  setFKindVal]  = useState<JobKind>('async');
  const [fPayload,  setFPayload]  = useState(DEFAULT_PAYLOADS['email:send']);
  const [fRetries,  setFRetries]  = useState(3);
  const [fSchedAt,  setFSchedAt]  = useState('');
  const [fIdemKey,  setFIdemKey]  = useState('');
  const [submitting, setSubmitting] = useState(false);

  // ── Fetch ────────────────────────────────────────────────────
  const fetchJobs = useCallback(async () => {
    try {
      const p = new URLSearchParams();
      if (fStatus) p.set('status', fStatus);
      if (fKind)   p.set('kind',   fKind);
      const res = await fetch(`${API}/jobs?${p}`);
      if (res.ok) setJobs(await res.json() ?? []);
    } catch { /* network error — keep stale data */ }
    finally { setLoading(false); }
  }, [fStatus, fKind]);

  const fetchCounters = useCallback(async () => {
    try {
      const res = await fetch(`${API}/counters`);
      if (res.ok) setCounters(await res.json() ?? []);
    } catch { /* ignore */ }
  }, []);

  const fetchWorkers = useCallback(async () => {
    try {
      const res = await fetch(`${API}/workers`);
      if (res.ok) setRegisteredWorkers(await res.json() ?? []);
    } catch { /* ignore */ }
  }, []);

  useEffect(() => {
    fetchJobs();
    fetchCounters();
    fetchWorkers();
    const id = setInterval(() => { fetchJobs(); fetchCounters(); }, 2000);
    return () => clearInterval(id);
  }, [fetchJobs, fetchCounters, fetchWorkers]);

  // ── Form handlers ────────────────────────────────────────────
  const onTypeChange = (t: string) => {
    setFType(t);
    setFPayload(DEFAULT_PAYLOADS[t] || '{}');
  };

  const onKindChange = (k: JobKind) => {
    setFKindVal(k);
    if (k === 'async') setFSchedAt('');
  };

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    try {
      const body: Record<string, unknown> = {
        type:        fType,
        kind:        fKindVal,
        payload:     fPayload,
        max_retries: fRetries,
      };
      if (fKindVal === 'scheduled' && fSchedAt)
        body.scheduled_at = new Date(fSchedAt).toISOString();
      if (fIdemKey.trim())
        body.idempotency_key = fIdemKey.trim();

      await fetch(`${API}/jobs`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      await fetchJobs();
    } finally {
      setSubmitting(false);
    }
  };

  // ── Stats ────────────────────────────────────────────────────
  const count = (s: JobState) => jobs.filter(j => j.status === s).length;
  const scheduled = jobs.filter(j => j.kind === 'scheduled' && j.status === 'queued').length;

  // ─────────────────────────────────────────────────────────────
  return (
    <div className="app">

      {/* Header */}
      <div className="panel header">
        <div className="header-title">
          <div className="header-dot" />
          <div>
            <h1>Jobber</h1>
            <p>Background job processing — async &amp; scheduled</p>
          </div>
        </div>
        <Activity size={18} style={{ color: 'var(--text-muted)' }} />
      </div>

      {/* Stats */}
      <div className="stats">
        <div className="stat stat-queued">
          <span className="stat-val">{count('queued')}</span>
          <span className="stat-label">Queued</span>
        </div>
        <div className="stat stat-scheduled">
          <span className="stat-val">{scheduled}</span>
          <span className="stat-label">Scheduled</span>
        </div>
        <div className="stat stat-progress">
          <span className="stat-val">{count('in_progress')}</span>
          <span className="stat-label">In Progress</span>
        </div>
        <div className="stat stat-completed">
          <span className="stat-val">{count('completed')}</span>
          <span className="stat-label">Completed</span>
        </div>
        <div className="stat stat-dead">
          <span className="stat-val">{count('dead')}</span>
          <span className="stat-label">Dead</span>
        </div>
      </div>

      {/* Main layout */}
      <div className="layout">

        {/* Sidebar */}
        <div className="sidebar">

          {/* Enqueue form */}
          <div className="panel form-panel">
            <h2><PlusCircle size={15} /> Enqueue Job</h2>
            <form onSubmit={onSubmit}>

              <div className="form-row">
                <label>Job Type</label>
                <select className="select" value={fType}
                  onChange={e => onTypeChange(e.target.value)}>
                  {registeredWorkers.length > 0 ? (
                    registeredWorkers.map(t => <option key={t}>{t}</option>)
                  ) : (
                    JOB_TYPES.map(t => <option key={t}>{t}</option>)
                  )}
                </select>
              </div>

              <div className="form-row">
                <label>Execution Mode</label>
                <div className="kind-toggle">
                  <button type="button"
                    className={`kind-option ${fKindVal === 'async' ? 'active-async' : ''}`}
                    onClick={() => onKindChange('async')}>
                    <Zap size={13} /> Async
                  </button>
                  <button type="button"
                    className={`kind-option ${fKindVal === 'scheduled' ? 'active-scheduled' : ''}`}
                    onClick={() => onKindChange('scheduled')}>
                    <CalendarClock size={13} /> Scheduled
                  </button>
                </div>
              </div>

              {fKindVal === 'scheduled' && (
                <div className="form-row">
                  <label>Run At</label>
                  <input type="datetime-local" className="input" value={fSchedAt}
                    onChange={e => setFSchedAt(e.target.value)}
                    min={new Date().toISOString().slice(0, 16)} required />
                </div>
              )}

              <div className="form-row">
                <label>Payload (JSON)</label>
                <textarea className="textarea" rows={4} value={fPayload}
                  onChange={e => setFPayload(e.target.value)} />
              </div>

              <div className="form-grid-2">
                <div className="form-row" style={{ marginBottom: 0 }}>
                  <label>Max Retries</label>
                  <input type="number" className="input" min={0} max={10} value={fRetries}
                    onChange={e => setFRetries(parseInt(e.target.value) || 0)} />
                </div>
                <div className="form-row" style={{ marginBottom: 0 }}>
                  <label>Idempotency Key</label>
                  <input type="text" className="input" placeholder="optional"
                    value={fIdemKey} onChange={e => setFIdemKey(e.target.value)} />
                </div>
              </div>

              <button type="submit" className="btn-submit" disabled={submitting}>
                <PlusCircle size={16} />
                {submitting ? 'Enqueuing…' : 'Enqueue Job'}
              </button>
            </form>
          </div>

          {/* Counters */}
          <div className="panel counters-panel">
            <h2><BarChart2 size={13} /> Live Counters</h2>
            <div className="counter-list">
              {counters.length === 0 ? (
                <div className="counters-empty">
                  Enqueue a <code>counter:increment</code> job to see live values here.
                </div>
              ) : counters.map(c => (
                <div className="counter-item" key={c.name}>
                  <span className="counter-name">{c.name}</span>
                  <span className="counter-val">{c.value}</span>
                </div>
              ))}
            </div>
          </div>

          {/* Registered Workers (Visibility Check) */}
          <div className="panel form-panel" style={{ padding: '1rem 1.25rem' }}>
             <h2 style={{ fontSize: '.75rem', marginBottom: '.75rem' }}>
               <Activity size={13} /> Registered Handlers
             </h2>
             <div style={{ display: 'flex', flexDirection: 'column', gap: '.4rem' }}>
               {registeredWorkers.length === 0 ? (
                 <div style={{ fontSize: '.7rem', color: 'var(--text-muted)' }}>Loading...</div>
               ) : (
                 registeredWorkers.map(w => (
                   <div key={w} style={{
                     fontSize: '.72rem',
                     display: 'flex',
                     alignItems: 'center',
                     gap: '.5rem',
                     color: 'var(--text-dim)'
                   }}>
                     <div style={{ width: '6px', height: '6px', borderRadius: '50%', background: 'var(--green)' }} />
                     <code>{w}</code>
                   </div>
                 ))
               )}
             </div>
          </div>

        </div>{/* /sidebar */}

        {/* Job list */}
        <div className="panel jobs-panel">
          <div className="jobs-header">
            <h2>Jobs {loading && <RefreshCw size={14} className="spin" style={{ marginLeft: '.5rem', color: 'var(--text-muted)' }} />}</h2>
            <div className="filters">
              <select className="filter-select" value={fStatus}
                onChange={e => setFStatus(e.target.value)}>
                <option value="">All statuses</option>
                <option value="queued">Queued</option>
                <option value="in_progress">In Progress</option>
                <option value="completed">Completed</option>
                <option value="dead">Dead</option>
              </select>
              <select className="filter-select" value={fKind}
                onChange={e => setFKind(e.target.value)}>
                <option value="">All kinds</option>
                <option value="async">Async</option>
                <option value="scheduled">Scheduled</option>
              </select>
              <button className="btn-refresh" onClick={fetchJobs} title="Refresh">
                <RefreshCw size={14} />
              </button>
            </div>
          </div>

          <div className="jobs-list">
            {jobs.length === 0 ? (
              <div className="empty">
                <Inbox size={40} />
                <p>No jobs found. Enqueue one to get started.</p>
              </div>
            ) : jobs.map(job => (
              <div className="job-card" key={job.id}>
                <div className="job-left">
                  <div className="job-id">{job.id}</div>

                  <div className="job-main">
                    <span className="job-type">{job.type}</span>

                    <span className={`badge badge-${job.status}`}>
                      {statusIcon(job.status)} {job.status.replace('_', ' ')}
                    </span>

                    <span className={`badge badge-${job.kind}`}>
                      {kindIcon(job.kind)} {job.kind}
                    </span>
                  </div>

                  <div className="job-meta">
                    <span>{ago(job.created_at)}</span>
                    <span>Attempts: {job.retries} / {job.max_retries}</span>
                    {job.kind === 'scheduled' && (
                      <span>Runs at {format(new Date(job.scheduled_at), 'MMM d, HH:mm')}</span>
                    )}
                    {job.idempotency_key && (
                      <span>Key: <code style={{ fontSize: '.7rem' }}>{job.idempotency_key}</code></span>
                    )}
                  </div>

                  {job.last_error && (
                    <div className="job-error" title={job.last_error}>{job.last_error}</div>
                  )}
                </div>

                <div className="job-right">
                  {job.status === 'in_progress' && (
                    <RefreshCw size={16} className="spin" style={{ color: 'var(--amber)' }} />
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>

      </div>{/* /layout */}
    </div>
  );
}
