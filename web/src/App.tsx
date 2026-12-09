import { Navigate, Route, Routes } from 'react-router-dom';
import { LoginPage } from './pages/LoginPage';
import { KeysPage } from './pages/KeysPage';

export function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/keys" element={<KeysPage />} />
      <Route path="*" element={<Navigate to="/keys" replace />} />
    </Routes>
  );
}
