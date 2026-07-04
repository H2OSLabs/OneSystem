// Base API client for OneSystem admin dashboard

const API_BASE = '/api/v1';

interface RequestOptions {
  method?: string;
  body?: unknown;
  params?: Record<string, string>;
}

class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

function getToken(): string | null {
  return localStorage.getItem('access_token');
}

export function setToken(token: string, refreshToken?: string) {
  localStorage.setItem('access_token', token);
  if (refreshToken) localStorage.setItem('refresh_token', refreshToken);
}

export function clearToken() {
  localStorage.removeItem('access_token');
  localStorage.removeItem('refresh_token');
}

export function isLoggedIn(): boolean {
  return !!getToken();
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const url = new URL(`${API_BASE}${path}`, window.location.origin);
  if (opts.params) {
    Object.entries(opts.params).forEach(([k, v]) => url.searchParams.set(k, v));
  }

  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  const token = getToken();
  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  const refreshToken = localStorage.getItem('refresh_token');
  if (refreshToken) {
    headers['X-Refresh-Token'] = refreshToken;
    headers['X-Client-ID'] = 'onesystem-cli';
  }

  const res = await fetch(url.toString(), {
    method: opts.method || 'GET',
    headers,
    body: opts.body ? JSON.stringify(opts.body) : undefined,
  });

  // Handle automatic token refresh from server
  const newAccessToken = res.headers.get('X-New-Access-Token');
  if (newAccessToken) {
    localStorage.setItem('access_token', newAccessToken);
    const newRefreshToken = res.headers.get('X-New-Refresh-Token');
    if (newRefreshToken) localStorage.setItem('refresh_token', newRefreshToken);
  }

  if (res.status === 401) {
    clearToken();
    window.location.hash = '#/login';
    throw new ApiError(401, 'Unauthorized');
  }

  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new ApiError(res.status, err.error || res.statusText);
  }

  if (res.status === 204) return undefined as T;
  return res.json();
}

// Auth
export const auth = {
  login: (username: string, password: string) =>
    request<{ access_token: string; refresh_token: string }>('/auth/login-native', {
      method: 'POST',
      body: { username, password, client_id: 'onesystem-cli' },
    }),
  me: () => request<{ username: string; email: string; sub: string; phone?: string }>('/auth/me'),
  logout: () => request<void>('/auth/logout', { method: 'POST' }),
};

// Resources
export interface Resource {
  apiVersion: string;
  kind: string;
  metadata: Record<string, unknown>;
  spec: Record<string, unknown>;
  status?: Record<string, unknown>;
  data?: Record<string, unknown>;
}

export interface ResourceList {
  items: Resource[];
  total: number;
  page: number;
  size: number;
}

export const resources = {
  list: (kind: string, page = 1, size = 20, params?: Record<string, string>) =>
    request<ResourceList>(`/${kind.toLowerCase()}s`, { params: { page: String(page), size: String(size), all_namespaces: 'true', ...params } }),
  get: (kind: string, name: string) =>
    request<Resource>(`/${kind.toLowerCase()}s/${name}`),
  create: (kind: string, body: unknown) =>
    request<Resource>(`/${kind.toLowerCase()}s`, { method: 'POST', body }),
  update: (kind: string, name: string, body: unknown) =>
    request<Resource>(`/${kind.toLowerCase()}s/${name}`, { method: 'PUT', body }),
  delete: (kind: string, name: string) =>
    request<void>(`/${kind.toLowerCase()}s/${name}`, { method: 'DELETE' }),
  search: (body: unknown) =>
    request<ResourceList>('/resources/search', { method: 'POST', body }),
};

// Namespaces
export interface Namespace {
  name: string;
  owner: string;
  created_at: string;
  members?: NamespaceMember[];
}

export interface NamespaceMember {
  namespace: string;
  user_id: string;
  role: string;
}

export const namespaces = {
  list: () => request<{ items: Namespace[]; total: number }>('/namespaces').then(r => r.items),
  get: (name: string) => request<Namespace>(`/namespaces/${name}`),
  create: (body: { name: string }) => request<Namespace>('/namespaces', { method: 'POST', body }),
  delete: (name: string) => request<void>(`/namespaces/${name}`, { method: 'DELETE' }),
  addMember: (ns: string, body: { user_id: string; role: string }) =>
    request<NamespaceMember>(`/namespaces/${ns}/members`, { method: 'POST', body }),
  removeMember: (ns: string, userId: string) =>
    request<void>(`/namespaces/${ns}/members/${userId}`, { method: 'DELETE' }),
};

// Admin
export interface Stats {
  total_resources: number;
  by_kind: Record<string, number>;
  total_namespaces: number;
  total_users: number;
  active_allocations: number;
}

export interface AuditLog {
  id: number;
  timestamp: string;
  user_id: string;
  user_email: string;
  action: string;
  kind: string;
  name: string;
  namespace: string;
  detail?: Record<string, unknown>;
  ip: string;
}

export interface AuditLogList {
  items: AuditLog[];
  total: number;
  page: number;
  size: number;
}

export interface DriverStatus {
  kind: string;
  resource_count: number;
  status: string;
}

export const admin = {
  stats: () => request<Stats>('/admin/stats'),
  capacityStats: () => request<{ capacity: Array<{ namespace: string; cpu_used: number; memory_used: number; gpu_used: number }> }>('/admin/stats/capacity'),
  namespaceStats: () => request<{ namespaces: Array<{ namespace: string; count: number }> }>('/admin/stats/namespaces'),
  auditLogs: (page = 1, size = 20, filters?: Record<string, string>) =>
    request<AuditLogList>('/admin/audit-logs', { params: { page: String(page), size: String(size), ...filters } }),
  bulkDelete: (kind: string, ids: string[]) =>
    request<{ deleted: number }>('/admin/bulk/delete', { method: 'POST', body: { kind, ids } }),
  bulkMove: (ids: string[], namespace: string) =>
    request<{ moved: number }>('/admin/bulk/move', { method: 'POST', body: { ids, namespace } }),
  drivers: () => request<{ drivers: DriverStatus[] }>('/admin/drivers'),
  eventbusStats: () => request<Record<string, unknown>>('/admin/eventbus/stats'),
};

// Agent Nodes (BareMetalServer with label agent=true)
export const agents = {
  list: () =>
    request<ResourceList>('/resources/search', {
      method: 'POST',
      body: { kind: 'BareMetalServer', labels: { agent: 'true' }, page: 1, size: 100, all_namespaces: true },
    }),
};
