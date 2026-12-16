export type Lead = {
  id: string;
  name: string;
  company: string;
  email: string;
  source: 'Web' | 'Referral' | 'Cold Outreach';
  status: 'New' | 'Contacted' | 'Qualified' | 'Disqualified';
  createdAt: string;
};

export type Contact = {
  id: string;
  name: string;
  email: string;
  phone?: string;
  company: string;
  notes: string[];
  lastContactedAt?: string;
};

export type DealStage = 'Lead In' | 'Contact Made' | 'Proposal Sent' | 'Negotiation' | 'Won' | 'Lost';

export type Deal = {
  id: string;
  title: string;
  value: number;
  stage: DealStage;
  contactId: string;
  owner: string;
  expectedCloseDate: string;
  updatedAt: string;
};

export type Activity = {
  id: string;
  type: 'Call' | 'Meeting' | 'Follow-up';
  subject: string;
  dueDate: string; // ISO string
  completed: boolean;
  contactId?: string;
  dealId?: string;
};

export type EmailMessage = {
  id: string;
  from: string;
  to: string;
  subject: string;
  body: string;
  timestamp: string;
  direction: 'inbound' | 'outbound';
  contactId?: string;
  dealId?: string;
};

export type State = {
  leads: Lead[];
  contacts: Contact[];
  deals: Deal[];
  activities: Activity[];
  emails: EmailMessage[];
};

export const STAGES: DealStage[] = ['Lead In', 'Contact Made', 'Proposal Sent', 'Negotiation', 'Won', 'Lost'];
export const LEAD_STATUSES: Lead['status'][] = ['New', 'Contacted', 'Qualified', 'Disqualified'];
export const LEAD_SOURCES: Lead['source'][] = ['Web', 'Referral', 'Cold Outreach'];
export const ACTIVITY_TYPES: Activity['type'][] = ['Call', 'Meeting', 'Follow-up'];
export const STAGE_PROBABILITY: Record<DealStage, number> = {
  'Lead In': 0.1,
  'Contact Made': 0.25,
  'Proposal Sent': 0.5,
  Negotiation: 0.8,
  Won: 1,
  Lost: 0,
};
export const OWNERS = ['Harry Potter', 'Ron Weasley', 'Ginny Weasley'];
