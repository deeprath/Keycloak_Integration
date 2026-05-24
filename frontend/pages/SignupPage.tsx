import React, { useState } from 'react';
import axios from 'axios';

const apiUrl = import.meta.env.VITE_API_URL || 'http://localhost:8080';

interface SignupPageProps {
  onShowLogin: () => void;
}

export const SignupPage: React.FC<SignupPageProps> = ({ onShowLogin }) => {
  const [form, setForm] = useState({
    first_name: '',
    last_name: '',
    email: '',
    password: '',
    company_name: '',
  });
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [loading, setLoading] = useState(false);

  const updateField = (field: keyof typeof form, value: string) => {
    setForm((current) => ({ ...current, [field]: value }));
  };

  const handleSignup = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError('');
    setMessage('');

    try {
      const csrf = await axios.get(`${apiUrl}/auth/csrf`, { withCredentials: true });
      const response = await axios.post(
        `${apiUrl}/auth/signup`,
        form,
        {
          withCredentials: true,
          headers: { 'X-CSRF-Token': csrf.data.csrf_token },
        }
      );

      setMessage(response.data?.message || 'Account created. You can now sign in.');
      setForm({
        first_name: '',
        last_name: '',
        email: '',
        password: '',
        company_name: '',
      });
    } catch (err: any) {
      setError(err.response?.data?.error || 'Signup failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="login-container">
      <div className="login-card">
        <h1>Create Account</h1>

        <form onSubmit={handleSignup}>
          <div className="field-row">
            <div className="form-group">
              <label htmlFor="first_name">First name</label>
              <input
                id="first_name"
                value={form.first_name}
                onChange={(e) => updateField('first_name', e.target.value)}
                required
              />
            </div>

            <div className="form-group">
              <label htmlFor="last_name">Last name</label>
              <input
                id="last_name"
                value={form.last_name}
                onChange={(e) => updateField('last_name', e.target.value)}
                required
              />
            </div>
          </div>

          <div className="form-group">
            <label htmlFor="company_name">Company name</label>
            <input
              id="company_name"
              value={form.company_name}
              onChange={(e) => updateField('company_name', e.target.value)}
              required
            />
          </div>

          <div className="form-group">
            <label htmlFor="signup_email">Email</label>
            <input
              id="signup_email"
              type="email"
              value={form.email}
              onChange={(e) => updateField('email', e.target.value)}
              placeholder="you@example.com"
              required
            />
          </div>

          <div className="form-group">
            <label htmlFor="signup_password">Password</label>
            <input
              id="signup_password"
              type="password"
              value={form.password}
              onChange={(e) => updateField('password', e.target.value)}
              minLength={12}
              required
            />
          </div>

          {error && <div className="error-message">{error}</div>}
          {message && <div className="success-message">{message}</div>}

          <button type="submit" disabled={loading}>
            {loading ? 'Creating account...' : 'Create Account'}
          </button>
        </form>

        <div className="form-footer">
          <p>
            Already have an account?{' '}
            <a href="/" onClick={(e) => {
              e.preventDefault();
              onShowLogin();
            }}>
              Sign in
            </a>
          </p>
        </div>
      </div>
    </div>
  );
};

export default SignupPage;
