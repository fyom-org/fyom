import { authRequest } from './request';
import type { ApiEnvelope } from './types';

export interface AdminUser {
  id: string;
  username: string;
  role: 'admin' | 'user' | 'guest' | string;
  disabled: boolean;
  preferred_language: string;
  oidc: boolean;
  current: boolean;
  created_at: string;
  updated_at: string;
}

export interface CreateAdminUserPayload {
  username: string;
  password: string;
  role: 'admin' | 'user';
}

export interface UpdateAdminUserPayload {
  role: 'admin' | 'user';
  disabled: boolean;
}

export async function listAdminUsers(): Promise<AdminUser[]> {
  const response = await authRequest.get<ApiEnvelope<AdminUser[]>>('/admin/users');
  return response.data.data;
}

export async function createAdminUser(payload: CreateAdminUserPayload): Promise<AdminUser> {
  const response = await authRequest.post<ApiEnvelope<AdminUser>>('/admin/users', payload);
  return response.data.data;
}

export async function updateAdminUser(
  id: string,
  payload: UpdateAdminUserPayload
): Promise<AdminUser> {
  const response = await authRequest.put<ApiEnvelope<AdminUser>>(
    `/admin/users/${encodeURIComponent(id)}`,
    payload
  );
  return response.data.data;
}

export async function resetAdminUserPassword(id: string, password: string): Promise<void> {
  await authRequest.put<ApiEnvelope<{ id: string; updated_at: string }>>(
    `/admin/users/${encodeURIComponent(id)}/password`,
    { password }
  );
}

export async function deleteAdminUser(id: string): Promise<void> {
  await authRequest.delete<ApiEnvelope<{ id: string }>>(
    `/admin/users/${encodeURIComponent(id)}`
  );
}