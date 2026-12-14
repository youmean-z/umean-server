import { Navigate, Route, Routes } from 'react-router-dom';
import { CategoriesPage } from './pages/CategoriesPage';
import { KeysPage } from './pages/KeysPage';
import { LoginPage } from './pages/LoginPage';
import { SitePage } from './pages/SitePage';

export function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/keys" element={<KeysPage />} />
      <Route path="/site" element={<SitePage />} />
      <Route path="/categories" element={<CategoriesPage />} />
      <Route path="*" element={<Navigate to="/keys" replace />} />
    </Routes>
  );
}
