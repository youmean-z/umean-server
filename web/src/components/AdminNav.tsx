import { Link } from 'react-router-dom';

type Page = 'keys' | 'site' | 'categories';

const links: Array<{ id: Page; to: string; label: string }> = [
  { id: 'keys', to: '/keys', label: '密钥' },
  { id: 'site', to: '/site', label: '站点' },
  { id: 'categories', to: '/categories', label: '分类' },
];

export function AdminNav({ current }: { current: Page }) {
  return (
    <nav className="admin-nav">
      {links.map((link) => (
        <Link
          key={link.id}
          to={link.to}
          className={current === link.id ? 'admin-nav-link active' : 'admin-nav-link'}
          aria-current={current === link.id ? 'page' : undefined}
        >
          {link.label}
        </Link>
      ))}
    </nav>
  );
}
