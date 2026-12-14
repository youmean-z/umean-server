import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { AdminNav } from '../components/AdminNav';
import { Modal } from '../components/Modal';

type Category = {
  id: number;
  name: string;
  sortOrder: number;
};

export function CategoriesPage() {
  const navigate = useNavigate();
  const [categories, setCategories] = useState<Category[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState('');
  const [createError, setCreateError] = useState<string | null>(null);
  const [renameTarget, setRenameTarget] = useState<Category | null>(null);
  const [renameName, setRenameName] = useState('');
  const [renameError, setRenameError] = useState<string | null>(null);

  async function ensureAuth(res: Response): Promise<boolean> {
    if (res.status === 401) {
      navigate('/login', { replace: true });
      return false;
    }
    return true;
  }

  async function refresh() {
    const res = await fetch('/api/admin/blog/categories', { credentials: 'include' });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setError('无法读取分类');
      return;
    }
    const data = (await res.json()) as { categories?: Category[] };
    setCategories(data.categories ?? []);
  }

  useEffect(() => {
    void refresh().catch(() => setError('无法连接服务器'));
  }, []);

  function openCreate() {
    setName('');
    setCreateError(null);
    setCreateOpen(true);
  }

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    setCreateError(null);
    const res = await fetch('/api/admin/blog/categories', {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name }),
    });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setCreateError('名称不能为空，且不超过 40 个字');
      return;
    }
    setCreateOpen(false);
    await refresh();
  }

  function openRename(category: Category) {
    setRenameTarget(category);
    setRenameName(category.name);
    setRenameError(null);
  }

  async function onRename(e: FormEvent) {
    e.preventDefault();
    if (!renameTarget) return;
    setRenameError(null);
    const res = await fetch(`/api/admin/blog/categories/${renameTarget.id}`, {
      method: 'PATCH',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: renameName }),
    });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setRenameError('改名失败');
      return;
    }
    setRenameTarget(null);
    await refresh();
  }

  async function remove(category: Category) {
    setError(null);
    const res = await fetch(`/api/admin/blog/categories/${category.id}`, {
      method: 'DELETE',
      credentials: 'include',
    });
    if (!(await ensureAuth(res))) return;
    if (!res.ok && res.status !== 204) {
      setError('删除失败');
      return;
    }
    await refresh();
  }

  async function move(index: number, delta: number) {
    const next = index + delta;
    if (next < 0 || next >= categories.length) return;
    const ids = categories.map((category) => category.id);
    const [id] = ids.splice(index, 1);
    ids.splice(next, 0, id);
    setError(null);
    const res = await fetch('/api/admin/blog/categories/order', {
      method: 'PUT',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids }),
    });
    if (!(await ensureAuth(res))) return;
    if (!res.ok) {
      setError('排序失败');
      return;
    }
    const data = (await res.json()) as { categories?: Category[] };
    setCategories(data.categories ?? []);
  }

  return (
    <main className="page page-wide">
      <header className="row">
        <div className="brand brand-compact">
          <img className="brand-logo" src="/umean.svg" alt="" width={56} height={56} />
          <div>
            <h1>管理台</h1>
            <p className="muted tight">一级菜单，顺序就是博客导航</p>
          </div>
        </div>
      </header>
      <AdminNav current="categories" />

      <section className="section">
        <div className="row section-head">
          <div>
            <h2>分类</h2>
            <p className="muted tight">从上到下就是博客菜单的顺序。</p>
          </div>
          <button type="button" onClick={openCreate}>
            添加分类
          </button>
        </div>

        {error ? <p className="error">{error}</p> : null}

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>名称</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {categories.length === 0 ? (
                <tr>
                  <td colSpan={2} className="muted">
                    暂无分类
                  </td>
                </tr>
              ) : (
                categories.map((category, index) => (
                  <tr key={category.id}>
                    <td>{category.name}</td>
                    <td>
                      <div className="toolbar">
                        <button
                          type="button"
                          className="ghost"
                          disabled={index === 0}
                          onClick={() => void move(index, -1)}
                        >
                          上移
                        </button>
                        <button
                          type="button"
                          className="ghost"
                          disabled={index === categories.length - 1}
                          onClick={() => void move(index, 1)}
                        >
                          下移
                        </button>
                        <button type="button" className="ghost" onClick={() => openRename(category)}>
                          改名
                        </button>
                        <button type="button" className="ghost" onClick={() => void remove(category)}>
                          删除
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      <Modal title="添加分类" open={createOpen} onClose={() => setCreateOpen(false)}>
        <form className="stack" onSubmit={(e) => void onCreate(e)}>
          <label>
            名称
            <input value={name} maxLength={40} onChange={(e) => setName(e.target.value)} required />
          </label>
          {createError ? <p className="error">{createError}</p> : null}
          <button type="submit">添加</button>
        </form>
      </Modal>

      <Modal
        title="改名"
        open={renameTarget != null}
        onClose={() => setRenameTarget(null)}
      >
        <form className="stack" onSubmit={(e) => void onRename(e)}>
          <label>
            名称
            <input
              value={renameName}
              maxLength={40}
              onChange={(e) => setRenameName(e.target.value)}
              required
            />
          </label>
          {renameError ? <p className="error">{renameError}</p> : null}
          <button type="submit">保存</button>
        </form>
      </Modal>
    </main>
  );
}
