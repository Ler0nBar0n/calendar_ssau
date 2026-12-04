import type { CampusEvent, EventCategory, PersonalTask } from './types';

const API_BASE = '/api/v1';

export interface BackendUser {
  id: number;
  email: string;
  full_name: string;
  role: 'student' | 'organizer' | 'admin';
  group_name: string;
}

export interface BackendDocument {
  id: number;
  kind: 'exemption' | 'thanks' | 'memo';
  user_id: number;
  event_id: number | null;
  created_at: string;
  links: {
    pdf: string;
    docx: string;
  };
}

interface BackendEvent {
  id: number;
  title: string;
  description: string;
  location: string;
  category_id: number;
  starts_at: string;
  ends_at: string;
  capacity: number | null;
  status: string;
  created_by: number;
}

const CATEGORY_ID_TO_FRONT: Record<number, EventCategory> = {
  1: 'science',
  2: 'volunteer',
  3: 'culture',
  4: 'culture',
  5: 'science',
};

const FRONT_TO_CATEGORY_ID: Record<EventCategory, number> = {
  science: 1,
  volunteer: 2,
  culture: 3,
};

function getToken(): string | null {
  return localStorage.getItem('token');
}

export function setToken(token: string | null) {
  if (token) {
    localStorage.setItem('token', token);
  } else {
    localStorage.removeItem('token');
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const token = getToken();
  const headers: Record<string, string> = {
    ...(options.headers as Record<string, string>),
  };
  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }
  if (options.body && !headers['Content-Type']) {
    headers['Content-Type'] = 'application/json';
  }

  const res = await fetch(`${API_BASE}${path}`, { ...options, headers });
  if (res.status === 204) {
    return undefined as T;
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.detail || `Ошибка сервера (${res.status})`);
  }
  return data as T;
}

function formatLocalDate(iso: string): string {
  const d = new Date(iso);
  const yyyy = d.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  return `${yyyy}-${mm}-${dd}`;
}

function formatLocalTime(iso: string): string {
  const d = new Date(iso);
  const hh = String(d.getHours()).padStart(2, '0');
  const min = String(d.getMinutes()).padStart(2, '0');
  return `${hh}:${min}`;
}

function mapEvent(ev: BackendEvent, registeredIds: Set<number>): CampusEvent {
  return {
    id: String(ev.id),
    date: formatLocalDate(ev.starts_at),
    startTime: formatLocalTime(ev.starts_at),
    endTime: formatLocalTime(ev.ends_at),
    title: ev.title,
    description: ev.description,
    location: ev.location,
    category: CATEGORY_ID_TO_FRONT[ev.category_id] || 'science',
    organizer: 'Организатор кампуса',
    seatsTotal: ev.capacity ?? 100,
    seatsTaken: registeredIds.has(ev.id) ? 1 : 0,
    isRegistered: registeredIds.has(ev.id),
    hasExcuseDoc: true,
  };
}

export const api = {
  async login(email: string, password: string): Promise<{ access_token: string; user: BackendUser }> {
    const res = await request<{ access_token: string; user: BackendUser }>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
    setToken(res.access_token);
    return res;
  },

  async register(email: string, password: string, full_name: string, group_name: string) {
    return request('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, password, full_name, group_name }),
    });
  },

  async getMe(): Promise<BackendUser> {
    return request<BackendUser>('/auth/me');
  },

  async getEvents(role: BackendUser['role']): Promise<CampusEvent[]> {
    const eventsRes = await request<{ items: BackendEvent[] }>('/events?limit=200');
    const registeredIds = new Set<number>();

    if (role === 'student') {
      const myRes = await request<{ items: { event: BackendEvent }[] }>('/events/my');
      for (const item of myRes.items) {
        registeredIds.add(item.event.id);
      }
    }

    return eventsRes.items.map((ev) => mapEvent(ev, registeredIds));
  },

  async registerForEvent(eventId: string) {
    return request(`/events/${eventId}/register`, { method: 'POST' });
  },

  async unregisterFromEvent(eventId: string) {
    return request(`/events/${eventId}/register`, { method: 'DELETE' });
  },

  async createEvent(payload: {
    title: string;
    date: string;
    startTime: string;
    endTime: string;
    location: string;
    description: string;
    category: EventCategory;
    capacity?: number;
  }) {
    const startsAt = new Date(`${payload.date}T${payload.startTime}:00`).toISOString();
    const endsAt = new Date(`${payload.date}T${payload.endTime || '23:59'}:00`).toISOString();

    return request<BackendEvent>('/admin/events', {
      method: 'POST',
      body: JSON.stringify({
        title: payload.title,
        description: payload.description,
        location: payload.location,
        category_id: FRONT_TO_CATEGORY_ID[payload.category] || 1,
        starts_at: startsAt,
        ends_at: endsAt,
        capacity: payload.capacity || 60,
        status: 'published',
      }),
    });
  },

  async getMonthPlans(year: number, month: number): Promise<PersonalTask[]> {
    const monthData = await request<{
      days: { date: string; plans_count: number }[];
    }>(`/calendar/month?year=${year}&month=${month}`);

    const daysWithPlans = monthData.days.filter((d) => d.plans_count > 0);
    const tasks: PersonalTask[] = [];

    await Promise.all(
      daysWithPlans.map(async (d) => {
        const dayData = await request<{
          items: { type: string; id: number; title: string; starts_at: string }[];
        }>(`/calendar/day?date=${d.date}`);

        for (const item of dayData.items) {
          if (item.type === 'plan') {
            tasks.push({
              id: String(item.id),
              date: formatLocalDate(item.starts_at),
              time: formatLocalTime(item.starts_at),
              title: item.title,
            });
          }
        }
      })
    );

    return tasks.sort((a, b) => `${a.date} ${a.time}`.localeCompare(`${b.date} ${b.time}`));
  },

  async createPlan(date: string, time: string, title: string): Promise<PersonalTask> {
    const start = new Date(`${date}T${time}:00`);
    const end = new Date(start.getTime() + 60 * 60 * 1000);
    const created = await request<{ id: number; title: string; starts_at: string }>('/calendar/plans', {
      method: 'POST',
      body: JSON.stringify({
        title,
        starts_at: start.toISOString(),
        ends_at: end.toISOString(),
        note: '',
      }),
    });
    return {
      id: String(created.id),
      date: formatLocalDate(created.starts_at),
      time: formatLocalTime(created.starts_at),
      title: created.title,
    };
  },

  async deletePlan(id: string) {
    return request(`/calendar/plans/${id}`, { method: 'DELETE' });
  },

  async getMyDocuments(): Promise<BackendDocument[]> {
    const res = await request<{ items: BackendDocument[] }>('/documents/my');
    return res.items;
  },

  async getAllDocuments(): Promise<BackendDocument[]> {
    const res = await request<{ items: BackendDocument[] }>('/documents');
    return res.items;
  },

  async getUsers(): Promise<BackendUser[]> {
    const res = await request<{ items: BackendUser[] }>('/admin/users?limit=200');
    return res.items;
  },

  async generateDocument(payload: {
    kind: 'exemption' | 'thanks' | 'memo';
    user_id?: number;
    event_id?: number;
    extra?: Record<string, string>;
  }): Promise<BackendDocument> {
    return request<BackendDocument>('/documents/generate', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  async downloadDocument(docId: number, format: 'pdf' | 'docx', filename: string) {
    const token = getToken();
    const res = await fetch(`${API_BASE}/documents/${docId}/download?format=${format}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.detail || 'Не удалось скачать документ');
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
};