import { useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';

type APIKeyRow = {
  id: string;
  name: string;
  keyPrefix: string;
  createdAt: string;
  revokedAt?: string | null;
};

/** Create / list / revoke sync API keys — wires to /api/admin/api-keys later. */
export function KeysPage() {
  const [keys, setKeys] = useState<APIKeyRow[]>([]);
  const [name, setName] = useState('desktop');
  const [createdSecret, setCreatedSecret] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function refresh() {
    setError(null);
    try {
      const res = await fetch('/api/admin/api-keys');
      if (res.status === 401) {
        setError('未登录');
        return;
      }
      if (!res.ok) {
        setError('暂无法拉取密钥列表（接口未实现）');
        return;
      }
      const data = (await res.json()) as { keys?: APIKeyRow[] };
      setKeys(data.keys ?? []);
    } catch {
      setError('无法连接服务器');
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    setCreatedSecret(null);
    setError(null);
    try {
      const res = await fetch('/api/admin/api-keys', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name }),
      });
      if (!res.ok) {
        setError('创建失败（接口未实现）');
        return;
      }
      const data = (await res.json()) as { key?: string };
      setCreatedSecret(data.key ?? null);
      await refresh();
    } catch {
      setError('无法连接服务器');
    }
  }

  return (
    <main className="page">
      <header className="row">
        <div>
          <h1>API Keys</h1>
          <p className="muted">给桌面端 / 手机端同步用。明文只在创建时显示一次。</p>
        </div>
        <Link to="/login">登录</Link>
      </header>

      <form className="stack" onSubmit={onCreate}>
        <label>
          名称
          <input value={name} onChange={(e) => setName(e.target.value)} required />
        </label>
        <button type="submit">创建</button>
      </form>

      {createdSecret ? (
        <p className="notice">
          新密钥（请立刻保存）：<code>{createdSecret}</code>
        </p>
      ) : null}
      {error ? <p className="error">{error}</p> : null}

      <ul className="list">
        {keys.length === 0 ? <li className="muted">暂无密钥</li> : null}
        {keys.map((k) => (
          <li key={k.id}>
            <strong>{k.name}</strong> · <code>{k.keyPrefix}…</code> · {k.createdAt}
          </li>
        ))}
      </ul>
    </main>
  );
}
