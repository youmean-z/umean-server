import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';

/** Admin username + password login. */
export function LoginPage() {
  const navigate = useNavigate();
  const [username, setUsername] = useState('admin');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      const res = await fetch('/api/admin/login', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      });
      if (!res.ok) {
        setError(res.status === 401 ? '用户名或密码错误' : '登录失败');
        return;
      }
      navigate('/keys');
    } catch {
      setError('无法连接服务器');
    }
  }

  return (
    <main className="page">
      <div className="brand">
        <img className="brand-logo" src="/umean.svg" alt="" width={72} height={72} />
        <div>
          <h1>umean</h1>
          <p className="muted tight">管理控制台</p>
        </div>
      </div>
      <form className="stack" onSubmit={onSubmit}>
        <label>
          用户名
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            required
          />
        </label>
        <label>
          密码
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
          />
        </label>
        {error ? <p className="error">{error}</p> : null}
        <button type="submit">登录</button>
      </form>
    </main>
  );
}
