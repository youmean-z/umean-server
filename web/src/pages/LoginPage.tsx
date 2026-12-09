import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';

/** Admin password login — wires to POST /api/admin/login later. */
export function LoginPage() {
  const navigate = useNavigate();
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      const res = await fetch('/api/admin/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ password }),
      });
      if (!res.ok) {
        setError('登录失败（接口尚未实现或密码错误）');
        return;
      }
      navigate('/keys');
    } catch {
      setError('无法连接服务器');
    }
  }

  return (
    <main className="page">
      <h1>umean</h1>
      <p className="muted">管理控制台</p>
      <form className="stack" onSubmit={onSubmit}>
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
