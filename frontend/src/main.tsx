import React, { useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { Armchair, ArrowDown, ArrowLeft, ArrowRight, AudioLines, BadgeCheck, BookOpen, Check, ChevronDown, CircleUserRound, Crown, Grid2X2, Headphones, HeartHandshake, ImagePlus, LogOut, Package, Plus, Search, ShoppingBag, SlidersHorizontal, Sparkles, Tag, Trash2, Upload, Wallet, Watch, X } from 'lucide-react';
import { api, money, token, type Category, type Product, type Purchase, type User } from './api';
import './styles.css';

type Modal = 'login' | 'register' | 'product' | 'form' | 'account' | 'history' | 'points' | null;
type Page = { items: Product[]; total: number; page: number; limit: number };
const categoryIcons = [Armchair, Headphones, Watch, BookOpen];
const emptyForm = { title: '', description: '', price: '', category_id: '1' };
const message = (e: unknown) => e instanceof Error ? e.message : 'Что-то пошло не так';

function Logo() {
  return <span className="brand"><span className="brand-mark"><svg viewBox="0 0 36 36" aria-hidden="true"><path d="M7 19C7 11 12 7 19 7c7 0 11 5 11 12v2H13c1 4 5 5 10 2l5 4c-4 4-8 6-14 5C9 29 7 25 7 19Z" fill="currentColor"/><path d="M13 16h11c-1-3-3-4-5-4s-5 1-6 4Z" fill="#7955b6"/></svg></span><span>EPlace<span className="brand-dot">.</span></span></span>;
}

function App() {
  const [categories, setCategories] = useState<Category[]>([]);
  const [top, setTop] = useState<Category | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [search, setSearch] = useState('');
  const [category, setCategory] = useState(0);
  const [page, setPage] = useState(1);
  const [data, setData] = useState<Page>({ items: [], total: 0, page: 1, limit: 12 });
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [range, setRange] = useState({ min: '', max: '' });
  const [rangeDraft, setRangeDraft] = useState({ min: '', max: '' });
  const [mine, setMine] = useState(false);
  const [modal, setModal] = useState<Modal>(null);
  const [selected, setSelected] = useState<Product | null>(null);
  const [editing, setEditing] = useState<Product | null>(null);
  const [form, setForm] = useState(emptyForm);
  const [formError, setFormError] = useState('');
  const [busy, setBusy] = useState(false);
  const [history, setHistory] = useState<Purchase[]>([]);
  const [toast, setToast] = useState('');
  const [revision, setRevision] = useState(0);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const refresh = () => setRevision(x => x + 1);
  const notify = (text: string) => setToast(text);
  const close = () => { if (!busy) { setModal(null); setFormError(''); } };
  const open = (m: Modal) => { setFormError(''); setModal(m); };

  useEffect(() => {
    api<Category[]>('/categories').then(setCategories).catch(e => setLoadError(message(e)));
    if (token()) api<User>('/me').then(setUser).catch(() => localStorage.removeItem('eplace-token'));
  }, []);
  useEffect(() => {
    api<Category>('/weekly-top').then(setTop).catch(() => {});
  }, [revision]);
  useEffect(() => {
    let active = true;
    setLoading(true);
    const timer = window.setTimeout(() => {
      const params = new URLSearchParams({ q: search, page: String(page), limit: '12' });
      if (category) params.set('category', String(category));
      if (range.min) params.set('min', range.min);
      if (range.max) params.set('max', range.max);
      if (mine) params.set('mine', 'true');
      api<Page>('/products?' + params).then(result => {
        if (active) { setData(result); setLoadError(''); }
      }).catch(e => { if (active) setLoadError(message(e)); }).finally(() => { if (active) setLoading(false); });
    }, 220);
    return () => { active = false; clearTimeout(timer); };
  }, [search, category, page, range, mine, revision]);
  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(''), 3500);
    return () => clearTimeout(timer);
  }, [toast]);
  useEffect(() => {
    if (!modal) return;
    const listener = (e: KeyboardEvent) => { if (e.key === 'Escape' && !busy) setModal(null); };
    document.addEventListener('keydown', listener);
    return () => document.removeEventListener('keydown', listener);
  }, [modal, busy]);
  const pages = useMemo(() => Math.max(1, Math.ceil(data.total / data.limit)), [data]);
  const goCatalog = (own = false, cat = 0) => {
    setMine(own); setCategory(cat); setPage(1); setSearch(''); setRange({ min: '', max: '' });
    setRangeDraft({ min: '', max: '' }); setModal(null);
    window.setTimeout(() => document.getElementById('catalog')?.scrollIntoView({ behavior: 'smooth' }), 30);
  };
  const startForm = (p: Product | null = null) => {
    if (!user) { open('login'); return; }
    setEditing(p);
    setForm(p ? { title: p.title, description: p.description, price: String(p.price), category_id: String(p.category_id) } : emptyForm);
    open('form');
  };
  const showProduct = (p: Product) => { setSelected(p); open('product'); };
  const run = async (fn: () => Promise<void>) => {
    setBusy(true); setFormError('');
    try { await fn(); } catch (e) { setFormError(message(e)); } finally { setBusy(false); }
  };
  const authenticate = (e: React.FormEvent) => {
    e.preventDefault();
    void run(async () => {
      const result = await api<{ token: string }>(modal === 'register' ? '/register' : '/login', {
        method: 'POST', body: JSON.stringify({ email, password }),
      });
      localStorage.setItem('eplace-token', result.token);
      setUser(await api<User>('/me')); setPassword(''); setModal(null); notify('Вы вошли в EPlace');
    });
  };
  const saveProduct = (e: React.FormEvent) => {
    e.preventDefault();
    void run(async () => {
      const body = JSON.stringify({ ...form, price: Number(form.price), category_id: Number(form.category_id) });
      const result = await api<{ id: number }>('/products' + (editing ? '/' + editing.id : ''), { method: editing ? 'PUT' : 'POST', body });
      const p = await api<Product>('/products/' + result.id);
      setEditing(p); setSelected(p); setModal('form'); refresh();
      notify(editing ? 'Изменения сохранены' : 'Товар создан. Можно добавить фото.');
    });
  };
  const upload = (file?: File) => {
    if (!file || !editing) return;
    void run(async () => {
      const body = new FormData(); body.append('file', file);
      await api('/products/' + editing.id + '/images', { method: 'POST', body });
      setEditing(await api<Product>('/products/' + editing.id)); refresh(); notify('Фото добавлено');
    });
  };
  const deleteImage = (url: string) => {
    if (!editing) return;
    void run(async () => {
      await api(url.replace('/api', ''), { method: 'DELETE' });
      setEditing(await api<Product>('/products/' + editing.id)); refresh();
    });
  };
  const deleteProduct = (p: Product) => {
    if (!window.confirm('Удалить товар «' + p.title + '»?')) return;
    void run(async () => {
      await api('/products/' + p.id, { method: 'DELETE' }); setModal(null); refresh(); notify('Товар удалён');
    });
  };
  const purchase = (p: Product) => {
    void run(async () => {
      const result = await api<{ points: number }>('/products/' + p.id + '/purchase', { method: 'POST' });
      setUser(await api<User>('/me')); setModal(null); refresh();
      notify(result.points ? 'Покупка оформлена · +1 E-балл' : 'Покупка оформлена');
    });
  };
  const showHistory = () => {
    open('history'); setHistory([]);
    void run(async () => { setHistory(await api<Purchase[]>('/purchases')); });
  };
  const logout = () => {
    localStorage.removeItem('eplace-token'); setUser(null); setModal(null); setMine(false); setPage(1); refresh(); notify('Вы вышли из аккаунта');
  };
  const modalTitle: Record<Exclude<Modal, null>, string> = {
    login: 'Вход в EPlace', register: 'Создать аккаунт', product: 'О товаре',
    form: editing ? 'Редактировать товар' : 'Новый товар', account: 'Личный кабинет',
    history: 'Мои покупки', points: 'Как работают E-баллы',
  };

  return <div className="app">
    <header className="site-header">
      <div className="header-inner">
        <button className="logo-button" onClick={() => { goCatalog(); window.scrollTo({ top: 0, behavior: 'smooth' }); }} aria-label="EPlace, главная"><Logo /></button>
        <div className="header-divider" />
        <label className="search-box"><Search size={20} /><input value={search} onChange={e => { setSearch(e.target.value); setPage(1); }} onFocus={() => {}} placeholder="Найти товары в EPlace" /><span className="search-hint">Поиск</span></label>
        <div className="header-actions">
          <button className="create-button" onClick={() => startForm()}><Plus size={19} /><span>Разместить</span></button>
          <button className="account-button" onClick={() => open(user ? 'account' : 'login')}><CircleUserRound size={21} /><span>{user ? 'Кабинет' : 'Войти'}</span><ChevronDown size={15} /></button>
        </div>
      </div>
    </header>
    <main className="main-wrap">
      <section className="hero">
        <div className="hero-copy">
          <div className="eyebrow"><Sparkles size={15} /> EPLACE CLUB</div>
          <h1>Находки, которые<br />приносят баллы<span>.</span></h1>
          <p>Покупайте товары из недельного топа и получайте E-баллы за каждую покупку.</p>
          <div className="hero-actions">
            <button className="top-chip" onClick={() => top && goCatalog(false, top.id)} disabled={!top}><Crown size={16} /> {top ? 'Топ недели · ' + top.name : 'Топ недели'}</button>
            <button className="text-button" onClick={() => open('points')}>Как это работает <ArrowRight size={16} /></button>
          </div>
        </div>
        <div className="hero-art" aria-hidden="true"><img src="/hero-art.svg" alt="" /></div>
      </section>
      <section className="catalog" id="catalog">
        <div className="section-heading">
          <div><div className="section-kicker"><span /> MARKETPLACE</div><h2>{mine ? 'Мои товары' : 'Каталог товаров'}</h2></div>
          <button className={'filter-button ' + (filtersOpen ? 'active' : '')} onClick={() => setFiltersOpen(!filtersOpen)}><SlidersHorizontal size={17} /> Фильтры</button>
        </div>
        {mine && <button className="back-link" onClick={() => goCatalog()}><ArrowLeft size={16} /> Весь каталог</button>}
        <div className="categories">
          <button className={'category-pill ' + (!category ? 'selected' : '')} onClick={() => { setCategory(0); setPage(1); }}><Grid2X2 size={17} /> Все товары</button>
          {categories.map((c, i) => { const Icon = categoryIcons[i] || Tag; return <button key={c.id} className={'category-pill ' + (category === c.id ? 'selected' : '')} onClick={() => { setCategory(c.id); setPage(1); }}><Icon size={17} /> {c.name}</button>; })}
        </div>
        {filtersOpen && <form className="filter-panel" onSubmit={e => { e.preventDefault(); setRange({ ...rangeDraft }); setPage(1); setFiltersOpen(false); }}>
          <label>Цена от, ₽<input type="number" min="0" value={rangeDraft.min} onChange={e => setRangeDraft({ ...rangeDraft, min: e.target.value })} placeholder="0" /></label>
          <label>Цена до, ₽<input type="number" min={rangeDraft.min || '0'} value={rangeDraft.max} onChange={e => setRangeDraft({ ...rangeDraft, max: e.target.value })} placeholder="Без ограничений" /></label>
          <button className="primary" type="submit">Применить</button>
          <button className="text-button" type="button" onClick={() => { setRange({ min: '', max: '' }); setRangeDraft({ min: '', max: '' }); setPage(1); setFiltersOpen(false); }}>Сбросить</button>
        </form>}
        <div className="results-line"><span>{loading ? 'Обновляем каталог…' : 'Найдено: ' + data.total}</span>{(range.min || range.max) && <span>Цена: {range.min || '0'}–{range.max || '∞'} ₽</span>}</div>
        {loadError ? <div className="empty-state"><p>{loadError}</p><button className="primary" onClick={refresh}>Повторить</button></div> :
          !loading && data.items.length === 0 ? <div className="empty-state"><Package size={32} /><h3>Товаров пока нет</h3><p>Попробуйте изменить поиск или фильтры.</p><button className="secondary" onClick={() => goCatalog()}>Сбросить фильтры</button></div> :
          <div className={'product-grid ' + (loading ? 'updating' : '')}>
            {data.items.map(p => <button className="product-card" key={p.id} onClick={() => showProduct(p)}>
              <div className="card-image">
                {p.images[0] ? <img src={p.images[0]} alt={p.title} loading="lazy" /> : <div className="image-placeholder"><ShoppingBag size={42} /></div>}
                {p.sold ? <span className="image-badge sold">Куплено</span> : p.category_id === top?.id && <span className="image-badge"><Sparkles size={13} /> +1 E-балл</span>}
              </div>
              <div className="card-body"><div className="card-category">{p.category}</div><h3>{p.title}</h3><div className="card-bottom"><strong>{money(p.price)}</strong><span className="card-arrow"><ArrowRight size={17} /></span></div></div>
            </button>)}
          </div>}
        {pages > 1 && <div className="pagination"><button className="secondary" disabled={page <= 1} onClick={() => setPage(page - 1)}><ArrowLeft size={16} /> Назад</button><span>{page} / {pages}</span><button className="secondary" disabled={page >= pages} onClick={() => setPage(page + 1)}>Далее <ArrowRight size={16} /></button></div>}
      </section>
    </main>
    <footer><Logo /><span>Маркетплейс интересных находок</span></footer>
    {modal && <div className="overlay" onMouseDown={e => { if (e.target === e.currentTarget) close(); }}>
      <section className={'dialog ' + (modal === 'product' || modal === 'form' ? 'wide' : '')} role="dialog" aria-modal="true" aria-label={modalTitle[modal]}>
        <div className="dialog-heading"><h2>{modalTitle[modal]}</h2><button className="icon-button" onClick={close} aria-label="Закрыть"><X size={20} /></button></div>
        {formError && <div className="error-box" role="alert">{formError}</div>}
        {(modal === 'login' || modal === 'register') && <form className="stack-form" onSubmit={authenticate}>
          <p className="muted">{modal === 'login' ? 'Войдите, чтобы покупать и размещать товары.' : 'Создайте аккаунт и собирайте E-баллы.'}</p>
          <label>Email<input type="email" required autoFocus value={email} onChange={e => setEmail(e.target.value)} placeholder="you@example.com" /></label>
          <label>Пароль<input type="password" required minLength={8} value={password} onChange={e => setPassword(e.target.value)} placeholder="Не менее 8 символов" /></label>
          <button className="primary" disabled={busy}>{modal === 'login' ? 'Войти' : 'Зарегистрироваться'}</button>
          <button type="button" className="text-button centered" onClick={() => open(modal === 'login' ? 'register' : 'login')}>{modal === 'login' ? 'Создать аккаунт' : 'Уже есть аккаунт? Войти'}</button>
        </form>}
        {modal === 'points' && <div className="stack-form"><div className="points-icon"><Sparkles /></div><p>Недельный топ — категория с наибольшим числом покупок с понедельника по UTC. При равенстве учитывается число неудалённых товаров.</p><p>За покупку товара из текущего топа вы получаете 1 E-балл. Баллы сохраняются в личном кабинете.</p><p className="muted">Покупки демонстрационные, оплата не проводится.</p><button className="primary" onClick={close}>Понятно</button></div>}
        {modal === 'account' && user && <div className="stack-form"><div className="account-summary"><CircleUserRound size={34} /><strong>{user.email}</strong></div><div className="balance"><Wallet size={22} /> <strong>{user.points} E-баллов</strong></div>
          <button className="secondary" onClick={() => goCatalog(true)}><Package size={18} /> Мои товары</button>
          <button className="secondary" onClick={showHistory}><ShoppingBag size={18} /> Мои покупки</button>
          <button className="text-button" onClick={logout}><LogOut size={17} /> Выйти</button></div>}
        {modal === 'history' && <div className="stack-form">{history.length ? history.map(p => <div className="history-row" key={p.id}><span>{p.title}<small>{new Date(p.created_at).toLocaleDateString('ru-RU')}</small></span><strong>+{p.points} E</strong></div>) : <p className="muted">Покупок пока нет.</p>}<button className="secondary" onClick={() => open('account')}><ArrowLeft size={16} /> В кабинет</button></div>}
        {modal === 'product' && selected && <div className="detail-layout">
          <div className="detail-image">{selected.images[0] ? <img src={selected.images[0]} alt={selected.title} /> : <div className="image-placeholder"><ShoppingBag size={48} /></div>}
            {selected.images.length > 1 && <div className="thumbs">{selected.images.map((url, i) => <button key={url} onClick={() => setSelected({ ...selected, images: [url, ...selected.images.filter(x => x !== url)] })}><img src={url} alt={'Фото ' + (i + 1)} /></button>)}</div>}
          </div>
          <div className="detail-copy"><div className="card-category">{selected.category}</div><h3>{selected.title}</h3><strong className="detail-price">{money(selected.price)}</strong><p>{selected.description}</p><small className="muted">Продавец · {selected.seller}</small>
            {selected.category_id === top?.id && !selected.sold && <div className="balance"><Sparkles size={18} /> +1 E-балл за покупку</div>}
            {user?.id === selected.seller_id ? <><button className="primary" onClick={() => startForm(selected)}>Редактировать</button><button className="danger" disabled={busy} onClick={() => deleteProduct(selected)}><Trash2 size={16} /> Удалить</button></> :
              <button className="primary" disabled={busy || selected.sold} onClick={() => user ? purchase(selected) : open('login')}><ShoppingBag size={18} /> {selected.sold ? 'Уже куплено' : user ? 'Купить' : 'Войти для покупки'}</button>}
          </div></div>}
        {modal === 'form' && <div className="stack-form">
          <form className="stack-form" onSubmit={saveProduct}>
            <label>Название<input required minLength={2} maxLength={120} value={form.title} onChange={e => setForm({ ...form, title: e.target.value })} placeholder="Например, лампа Luna" /></label>
            <label>Описание<textarea required minLength={5} maxLength={4000} value={form.description} onChange={e => setForm({ ...form, description: e.target.value })} /></label>
            <div className="form-row"><label>Цена, ₽<input type="number" required min="1" max="1000000000" value={form.price} onChange={e => setForm({ ...form, price: e.target.value })} /></label>
              <label>Категория<select value={form.category_id} onChange={e => setForm({ ...form, category_id: e.target.value })}>{categories.map(c => <option value={c.id} key={c.id}>{c.name}</option>)}</select></label></div>
            <button className="primary" disabled={busy}><Check size={17} /> {editing ? 'Сохранить' : 'Создать товар'}</button>
          </form>
          {editing && <div className="upload-area"><strong><ImagePlus size={18} /> Фотографии</strong><small className="muted">До 5 файлов, JPEG, PNG или WebP, до 5 МБ</small>
            <div className="thumbs">{editing.images.map(url => <div className="thumb" key={url}><img src={url} alt="Фото товара" /><button onClick={() => deleteImage(url)} disabled={busy} aria-label="Удалить фото"><X size={13} /></button></div>)}</div>
            <label className="secondary upload-label"><Upload size={16} /> Добавить фото<input type="file" accept="image/jpeg,image/png,image/webp" disabled={busy || editing.images.length >= 5} onChange={e => { upload(e.target.files?.[0]); e.target.value = ''; }} /></label>
          </div>}
        </div>}
      </section>
    </div>}
    {toast && <div className="toast" role="status"><BadgeCheck size={18} /> {toast}</div>}
  </div>;
}

createRoot(document.getElementById('root')!).render(<App />);
