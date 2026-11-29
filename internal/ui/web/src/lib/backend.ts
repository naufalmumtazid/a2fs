export const BACKEND_URL = (process.env.NEXT_PUBLIC_BACKEND_URL || 'http://127.0.0.1:8080').replace(/\/$/, '');

export const backendUrl = (path: string) => `${BACKEND_URL}/api/${path.replace(/^\/+/, '')}`;
