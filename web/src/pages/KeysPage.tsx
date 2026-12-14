import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { AdminNav } from '../components/AdminNav';
import { Modal } from '../components/Modal';

type APIKeyRow = {
  id: string;
  name: string;
  keyPrefix: string;
  createdAt: string;
  revokedAt?: string | null;
};

function formatDateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(d);
}

export function KeysPage() {
  const navigate = useNavigate();
  const [username, setUsername] = useState('');
  const [keys, setKeys] = useState<APIKeyRow[]>([]);
  const [error, setError] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [keyName, setKeyName] = useState('desktop');
  const [createdSecret, setCreatedSecret] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  const [accountOpen, setAccountOpen] = useState(false);
  const [accountUser, setAccountUser] = useState('');
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [accountError, setAccountError] = useState<string | null>(null);
  const [accountOk, setAccountOk] = useState<string | null>(null);

  async function ensureAuth(res: Response): Promise<boolean> {
    if (res.status === 401) {
      navigate('/login', { replace: true });
      return false;
    }
    return true;
  }

  async function refresh() {
    setError(null);
    try {
      const meRes = await fetch('/api/admin/me', { credentials: 'include' });
      if (!(await ensureAuth(meRes))) return;
      if (!meRes.ok) {
        setError('无法读取账号信息');
        return;
      }
      const me = (await meRes.json()) as { username?: string };
      setUsername(me.username ?? '');
      setAccountUser(me.username ?? '');

      const res = await fetch('/api/admin/api-keys', { credentials: 'include' });
      if (!(await ensureAuth(res))) return;
      if (!res.ok) {
        setError('无法拉取密钥列表');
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

  async function onLogout() {
    await fetch('/api/admin/logout', { method: 'POST', credentials: 'include' });
    navigate('/login', { replace: true });
  }

  function openCreate() {
    setKeyName('desktop');
    setCreatedSecret(null);
    setCopied(false);
    setCreateError(null);
    setCreateOpen(true);
  }

  async function copySecret() {
    if (!createdSecret) return;
    try {
      await navigator.clipboard.writeText(createdSecret);
      setCopied(true);
    } catch {
      setCreateError('复制失败，请手动选择复制');
    }
  }

  function openAccount() {
    setAccountUser(username);
    setCurrentPassword('');
    setNewPassword('');
    setConfirmPassword('');
    setAccountError(null);
    setAccountOk(null);
    setAccountOpen(true);
  }

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    setCreatedSecret(null);
    setCreateError(null);
    try {
      const res = await fetch('/api/admin/api-keys', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: keyName }),
      });
      if (!(await ensureAuth(res))) return;
      if (!res.ok) {
        setCreateError('创建失败');
        return;
      }
      const data = (await res.json()) as { key?: string };
      setCreatedSecret(data.key ?? null);
      await refresh();
    } catch {
      setCreateError('无法连接服务器');
    }
  }

  async function onRevoke(id: string) {
    if (!window.confirm('确定吊销该 API Key？')) return;
    setError(null);
    try {
      const res = await fetch(`/api/admin/api-keys/${id}`, {
        method: 'DELETE',
        credentials: 'include',
      });
      if (!(await ensureAuth(res))) return;
      if (!res.ok) {
        setError('吊销失败');
        return;
      }
      await refresh();
    } catch {
      setError('无法连接服务器');
    }
  }

  async function onUpdateAccount(e: FormEvent) {
    e.preventDefault();
    setAccountError(null);
    setAccountOk(null);
    if (newPassword && newPassword !== confirmPassword) {
      setAccountError('两次输入的新密码不一致');
      return;
    }
    try {
      const res = await fetch('/api/admin/account', {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          username: accountUser,
          currentPassword,
          newPassword: newPassword || undefined,
          confirmPassword: newPassword ? confirmPassword : undefined,
        }),
      });
      if (!(await ensureAuth(res))) return;
      if (!res.ok) {
        const data = (await res.json().catch(() => null)) as { error?: string } | null;
        setAccountError(data?.error ?? '修改失败');
        return;
      }
      const data = (await res.json()) as { username?: string };
      setUsername(data.username ?? accountUser);
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setAccountOk('已保存');
    } catch {
      setAccountError('无法连接服务器');
    }
  }

  return (
    <main className="page page-wide">
      <header className="row">
        <div className="brand brand-compact">
          <img className="brand-logo" src="/umean.svg" alt="" width={56} height={56} />
          <div>
            <h1>管理台</h1>
            <p className="muted tight">当前用户：{username || '…'}</p>
          </div>
        </div>
        <div className="toolbar">
          <button type="button" className="ghost" onClick={openAccount}>
            修改账号
          </button>
          <button type="button" className="ghost" onClick={() => void onLogout()}>
            退出
          </button>
        </div>
      </header>
      <AdminNav current="keys" />

      <section className="section">
        <div className="row section-head">
          <div>
            <h2>API Keys</h2>
            <p className="muted tight">桌面 / 手机同步用。明文只在创建时显示一次。</p>
          </div>
          <button type="button" onClick={openCreate}>
            创建 API Key
          </button>
        </div>

        {error ? <p className="error">{error}</p> : null}

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>名称</th>
                <th>前缀</th>
                <th>创建时间</th>
                <th>状态</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {keys.length === 0 ? (
                <tr>
                  <td colSpan={5} className="muted">
                    暂无密钥
                  </td>
                </tr>
              ) : (
                keys.map((k) => (
                  <tr key={k.id}>
                    <td>{k.name}</td>
                    <td>
                      <code>{k.keyPrefix}…</code>
                    </td>
                    <td>{formatDateTime(k.createdAt)}</td>
                    <td>{k.revokedAt ? '已吊销' : '有效'}</td>
                    <td>
                      {!k.revokedAt ? (
                        <button type="button" className="ghost" onClick={() => void onRevoke(k.id)}>
                          吊销
                        </button>
                      ) : null}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      <Modal title="创建 API Key" open={createOpen} onClose={() => setCreateOpen(false)}>
        {createdSecret ? (
          <div className="stack">
            <p className="notice">
              新密钥（请立刻保存）：
              <br />
              <code>{createdSecret}</code>
            </p>
            <div className="toolbar">
              <button type="button" onClick={() => void copySecret()}>
                {copied ? '已复制' : '复制'}
              </button>
              <button type="button" className="ghost" onClick={() => setCreateOpen(false)}>
                完成
              </button>
            </div>
          </div>
        ) : (
          <form className="stack" onSubmit={onCreate}>
            <label>
              名称
              <input value={keyName} onChange={(e) => setKeyName(e.target.value)} required />
            </label>
            {createError ? <p className="error">{createError}</p> : null}
            <button type="submit">创建</button>
          </form>
        )}
      </Modal>

      <Modal title="修改账号" open={accountOpen} onClose={() => setAccountOpen(false)}>
        <form className="stack" onSubmit={onUpdateAccount}>
          <label>
            用户名
            <input value={accountUser} onChange={(e) => setAccountUser(e.target.value)} required />
          </label>
          <label>
            当前密码
            <input
              type="password"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              autoComplete="current-password"
              required
            />
          </label>
          <label>
            新密码（可选）
            <input
              type="password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              autoComplete="new-password"
            />
          </label>
          <label>
            确认新密码
            <input
              type="password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              autoComplete="new-password"
            />
          </label>
          {accountError ? <p className="error">{accountError}</p> : null}
          {accountOk ? <p className="notice">{accountOk}</p> : null}
          <button type="submit">保存</button>
        </form>
      </Modal>
    </main>
  );
}
