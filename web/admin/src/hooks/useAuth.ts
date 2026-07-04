import { useState, useEffect, useCallback } from 'react';
import { auth as authApi, setToken, clearToken, isLoggedIn } from '../services/api';

export interface UserInfo {
  username: string;
  email: string;
  sub: string;
  phone?: string;
  role?: string;
}

export function useAuth() {
  const [user, setUser] = useState<UserInfo | null>(null);
  const [loading, setLoading] = useState(true);

  const fetchMe = useCallback(async () => {
    if (!isLoggedIn()) {
      setUser(null);
      setLoading(false);
      return;
    }
    try {
      const info = await authApi.me();
      setUser(info as UserInfo);
    } catch {
      setUser(null);
      clearToken();
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchMe();
  }, [fetchMe]);

  const login = async (username: string, password: string) => {
    const res = await authApi.login(username, password);
    setToken(res.access_token, res.refresh_token);
    await fetchMe();
  };

  const logout = async () => {
    try {
      await authApi.logout();
    } catch { /* ignore */ }
    clearToken();
    setUser(null);
  };

  return { user, loading, login, logout, isLoggedIn: !!user };
}
