import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { api, ApiError } from './api';
import type { Activity, Contact, Deal, DealStage, Lead, State } from './types';

export const ME = 'me@crm.local';
const EMPTY: State = { leads: [], contacts: [], deals: [], activities: [], emails: [] };

type Status = 'loading' | 'ready' | 'unauthorized' | 'error';

type Actions = {
  resetDemoData: () => void;
  addDeal: (d: Pick<Deal, 'title' | 'value' | 'contactId' | 'owner' | 'expectedCloseDate'>) => void;
  addLead: (l: Pick<Lead, 'name' | 'company' | 'email' | 'source' | 'status'>) => void;
  addContact: (c: Pick<Contact, 'name' | 'email' | 'company'> & { phone?: string }) => void;
  moveDeal: (id: string, stage: DealStage) => void;
  setLeadStatus: (id: string, status: Lead['status']) => void;
  convertLead: (id: string) => void;
  addNote: (contactId: string, text: string) => void;
  addActivity: (a: Omit<Activity, 'id' | 'completed'>) => void;
  updateActivity: (id: string, patch: Partial<Activity>) => void;
  toggleActivity: (id: string) => void;
  simulateEmail: () => void;
  sendEmail: (to: string, subject: string, body: string) => void;
  assignEmail: (id: string, contactId: string) => void;
};

type Ctx = State & Actions & { status: Status; error: string; clearError: () => void; refresh: () => Promise<void> };
const StoreCtx = createContext<Ctx | null>(null);

/**
 * All data lives in the Go server (SQLite). Actions call the API and then
 * reload the whole state, so server-side rules (lead conversion, email
 * auto-association, lastContactedAt) are never duplicated here. Stage moves
 * and checkbox toggles are applied optimistically for instant feedback.
 */
export function StoreProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<State>(EMPTY);
  const [status, setStatus] = useState<Status>('loading');
  const [error, setError] = useState('');

  const refresh = useCallback(async () => {
    try {
      setState(await api<State>('/state'));
      setStatus('ready');
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) setStatus('unauthorized');
      else {
        setStatus('error');
        setError(e instanceof Error ? e.message : String(e));
      }
    }
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  const actions = useMemo<Actions>(() => {
    const run = (call: () => Promise<unknown>, optimistic?: (s: State) => State) => {
      if (optimistic) setState(optimistic);
      call()
        .catch((e) => setError(e instanceof Error ? e.message : String(e)))
        .finally(refresh);
    };
    const patchDeal = (id: string, p: Partial<Deal>) => (s: State) => ({ ...s, deals: s.deals.map((d) => (d.id === id ? { ...d, ...p } : d)) });
    const patchActivity = (id: string, p: Partial<Activity>) => (s: State) => ({ ...s, activities: s.activities.map((a) => (a.id === id ? { ...a, ...p } : a)) });

    return {
      resetDemoData: () => run(() => api('/admin/reset', 'POST')),
      addDeal: (d) => run(() => api('/deals', 'POST', d)),
      addLead: (l) => run(() => api('/leads', 'POST', l)),
      addContact: (c) => run(() => api('/contacts', 'POST', c)),
      moveDeal: (id, stage) => run(() => api(`/deals/${id}`, 'PATCH', { stage }), patchDeal(id, { stage })),
      setLeadStatus: (id, status) =>
        run(() => api(`/leads/${id}`, 'PATCH', { status }), (s) => ({ ...s, leads: s.leads.map((l) => (l.id === id ? { ...l, status } : l)) })),
      convertLead: (id) => run(() => api(`/leads/${id}/convert`, 'POST')),
      addNote: (contactId, text) => run(() => api(`/contacts/${contactId}/notes`, 'POST', { text })),
      addActivity: (a) => run(() => api('/activities', 'POST', a)),
      updateActivity: (id, patch) => run(() => api(`/activities/${id}`, 'PATCH', patch)),
      toggleActivity: (id) => {
        const a = state.activities.find((x) => x.id === id);
        if (a) run(() => api(`/activities/${id}`, 'PATCH', { completed: !a.completed }), patchActivity(id, { completed: !a.completed }));
      },
      simulateEmail: () => run(() => api('/emails/simulate', 'POST')),
      sendEmail: (to, subject, body) => run(() => api('/emails', 'POST', { from: ME, to, subject, body, direction: 'outbound' })),
      assignEmail: (id, contactId) => run(() => api(`/emails/${id}`, 'PATCH', { contactId })),
    };
  }, [refresh, state.activities]);

  const value = { ...state, ...actions, status, error, clearError: () => setError(''), refresh };
  return <StoreCtx.Provider value={value}>{children}</StoreCtx.Provider>;
}

export function useStore() {
  const v = useContext(StoreCtx);
  if (!v) throw new Error('useStore must be used inside StoreProvider');
  return v;
}
