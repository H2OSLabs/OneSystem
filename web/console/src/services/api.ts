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
  return localStorage.getItem('console_access_token');
}

export function setToken(token: string, refreshToken?: string) {
  localStorage.setItem('console_access_token', token);
  if (refreshToken) localStorage.setItem('console_refresh_token', refreshToken);
}

export function clearToken() {
  localStorage.removeItem('console_access_token');
  localStorage.removeItem('console_refresh_token');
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
  if (token) headers['Authorization'] = `Bearer ${token}`;

  const refreshToken = localStorage.getItem('console_refresh_token');
  if (refreshToken) {
    headers['X-Refresh-Token'] = refreshToken;
    headers['X-Client-ID'] = 'onesystem-cli';
  }

  const res = await fetch(url.toString(), {
    method: opts.method || 'GET',
    headers,
    body: opts.body ? JSON.stringify(opts.body) : undefined,
  });

  const newAccessToken = res.headers.get('X-New-Access-Token');
  if (newAccessToken) {
    localStorage.setItem('console_access_token', newAccessToken);
    const newRT = res.headers.get('X-New-Refresh-Token');
    if (newRT) localStorage.setItem('console_refresh_token', newRT);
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
  me: () => request<{ username: string; email: string; sub: string; phone?: string; role?: string }>('/auth/me'),
  logout: () => request<void>('/auth/logout', { method: 'POST' }),
};

// Resources (user-scoped: backend filters by owner automatically)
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
    request<ResourceList>(`/${kind.toLowerCase()}s`, { params: { page: String(page), size: String(size), ...params } }),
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
};

// Secrets
export const secrets = {
  encrypt: (data: Record<string, string>) =>
    request<Record<string, unknown>>('/secrets/encrypt', { method: 'POST', body: { data } }),
  generatePassword: (length = 32) =>
    request<{ password: string }>('/secrets/generate-password', { method: 'POST', body: { length } }),
  generateKeypair: () =>
    request<{ public_key: string; private_key: string }>('/secrets/generate-keypair', { method: 'POST' }),
};

// SSH CA
export const sshca = {
  cert: (body: { machine_name: string; public_key: string; principals?: string[] }) =>
    request<{ certificate: string }>('/sshca/cert', { method: 'POST', body }),
  health: () => request<{ status: string }>('/sshca/health'),
};
