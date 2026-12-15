export type Category = { id: number; name: string };
export type Product = {
  id: number; seller_id: number; category_id: number; title: string; description: string;
  price: number; category: string; seller: string; created_at: string; sold: boolean; images: string[];
};
export type User = { id: number; email: string; points: number };
export type Purchase = { id: number; product_id: number; title: string; points: number; created_at: string };
export const token = () => localStorage.getItem('eplace-token') || '';
export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  if (token()) headers.set('Authorization', 'Bearer ' + token());
  if (options.body && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json');
  const response = await fetch('/api' + path, { ...options, headers });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || 'Ошибка запроса');
  return data as T;
}
export const money = (n: number) => new Intl.NumberFormat('ru-RU').format(n) + ' ₽';
