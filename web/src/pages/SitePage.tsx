import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { AdminNav } from '../components/AdminNav';
import { PictureCard } from '../components/PictureCard';

type Site = {
  title: string;
  description: string;
  siteUrl: string;
  lang: string;
  logoUrl: string;
  faviconUrl: string;
};

const emptySite: Site = {
  title: '',
  description: '',
  siteUrl: '',
  lang: 'zh-CN',
  logoUrl: '',
  faviconUrl: '',
};

export function SitePage() {
  const navigate = useNavigate();
  const [site, setSite] = useState<Site>(emptySite);
  const [error, setError] = useState<string | null>(null);
  const [ok, setOk] = useState<string | null>(null);
  const [previewTick, setPreviewTick] = useState(0);

  async function ensureAuth(res: Response): Promise<boolean> {
    if (res.status === 401) {
      navigate('/login', { replace: true });
      return false;
    }
    return true;
  }

  async function refresh() {
    const res = await fetch('/api/admin/blog/site', { credentials: 'include' });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setError('无法读取站点设置');
      return;
    }
    setSite((await res.json()) as Site);
  }

  useEffect(() => {
    void refresh().catch(() => setError('无法连接服务器'));
  }, []);

  async function onSave(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setOk(null);
    const res = await fetch('/api/admin/blog/site', {
      method: 'PUT',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        title: site.title,
        description: site.description,
        siteUrl: site.siteUrl,
        lang: site.lang,
      }),
    });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setError('保存失败，请检查站点地址和语言');
      return;
    }
    setSite((await res.json()) as Site);
    setOk('已保存');
  }

  async function upload(kind: 'logo' | 'favicon', file: File | undefined) {
    if (!file) return;
    setError(null);
    setOk(null);
    const body = new FormData();
    body.set('file', file);
    const res = await fetch(`/api/admin/blog/${kind}`, {
      method: 'POST',
      credentials: 'include',
      body,
    });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setError('只接受 PNG、JPEG、WebP、GIF，favicon 还可以是 ICO，且不超过 2MB');
      return;
    }
    setSite((await res.json()) as Site);
    setPreviewTick(Date.now());
  }

  async function clear(kind: 'logo' | 'favicon') {
    setError(null);
    setOk(null);
    const res = await fetch(`/api/admin/blog/${kind}`, {
      method: 'DELETE',
      credentials: 'include',
    });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setError('清除失败');
      return;
    }
    setSite((await res.json()) as Site);
  }

  const logoSrc = site.logoUrl ? `${site.logoUrl}?t=${previewTick}` : '';
  const faviconSrc = site.faviconUrl ? `${site.faviconUrl}?t=${previewTick}` : '';

  return (
    <main className="page page-wide">
      <header className="row">
        <div className="brand brand-compact">
          <img className="brand-logo" src="/umean.svg" alt="" width={56} height={56} />
          <div>
            <h1>站点</h1>
            <p className="muted tight">博客标题、简介和外观</p>
          </div>
        </div>
      </header>
      <AdminNav current="site" />

      <form className="stack" onSubmit={(e) => void onSave(e)}>
        <label>
          标题
          <input
            value={site.title}
            maxLength={80}
            onChange={(e) => setSite({ ...site, title: e.target.value })}
          />
        </label>
        <label>
          简介
          <textarea
            value={site.description}
            maxLength={300}
            rows={4}
            onChange={(e) => setSite({ ...site, description: e.target.value })}
          />
        </label>
        <label>
          站点地址
          <input
            value={site.siteUrl}
            placeholder="https://youmean.cn"
            onChange={(e) => setSite({ ...site, siteUrl: e.target.value })}
          />
        </label>
        <label>
          语言
          <input
            value={site.lang}
            onChange={(e) => setSite({ ...site, lang: e.target.value })}
          />
        </label>
        {error ? <p className="error">{error}</p> : null}
        {ok ? <p className="notice">{ok}</p> : null}
        <button type="submit">保存</button>
      </form>

      <section className="section">
        <h2>外观</h2>
        <p className="muted">PNG、JPEG、WebP、GIF，favicon 还可以是 ICO，不超过 2MB。</p>
        <div className="picture-row">
          <PictureCard
            label="Logo"
            src={logoSrc}
            accept="image/png,image/jpeg,image/webp,image/gif"
            onFile={(file) => void upload('logo', file)}
            onClear={() => void clear('logo')}
          />
          <PictureCard
            label="Favicon"
            src={faviconSrc}
            accept="image/png,image/jpeg,image/webp,image/gif,image/x-icon,.ico"
            onFile={(file) => void upload('favicon', file)}
            onClear={() => void clear('favicon')}
          />
        </div>
      </section>
    </main>
  );
}
