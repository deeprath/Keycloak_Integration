import React, { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import axios from 'axios';
import LoginPage from '../pages/LoginPage';
import SignupPage from '../pages/SignupPage';
import './styles.css';

const apiUrl = import.meta.env.VITE_API_URL || 'http://localhost:8080';

function App() {
  const [user, setUser] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  const [view, setView] = useState(window.location.pathname === '/signup' ? 'signup' : 'login');

  const loadUser = async () => {
    try {
      const response = await axios.get(`${apiUrl}/auth/me`, { withCredentials: true });
      setUser(response.data);
    } catch {
      setUser(null);
    } finally {
      setLoading(false);
    }
  };

  const logout = async () => {
    const csrf = await axios.get(`${apiUrl}/auth/csrf`, { withCredentials: true });
    await axios.post(
      `${apiUrl}/auth/logout`,
      {},
      { withCredentials: true, headers: { 'X-CSRF-Token': csrf.data.csrf_token } }
    );
    setUser(null);
  };

  useEffect(() => {
    loadUser();
  }, []);

  if (loading) {
    return <main className="shell">Loading...</main>;
  }

  if (!user) {
    if (view === 'signup') {
      return <SignupPage onShowLogin={() => {
        window.history.pushState({}, '', '/');
        setView('login');
      }} />;
    }

    return <LoginPage onSuccess={loadUser} onShowSignup={() => {
      window.history.pushState({}, '', '/signup');
      setView('signup');
    }} />;
  }

  return (
    <main className="shell">
      <section className="panel">
        <h1>Authenticated</h1>
        <dl>
          <dt>Email</dt>
          <dd>{user.email}</dd>
          <dt>Name</dt>
          <dd>{user.name || 'Not provided'}</dd>
          <dt>Roles</dt>
          <dd>{(user.roles || []).join(', ') || 'none'}</dd>
        </dl>
        <button onClick={logout}>Logout</button>
      </section>
    </main>
  );
}

createRoot(document.getElementById('root')!).render(<App />);
