import React, { useState } from 'react';
import axios from 'axios';

const apiUrl = import.meta.env.VITE_API_URL || 'http://localhost:8080';

interface LoginPageProps {
  onSuccess: () => void;
  onShowSignup: () => void;
}

export const LoginPage: React.FC<LoginPageProps> = ({ onSuccess, onShowSignup }) => {
  const [email, setEmail] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError('');

    try {
      const csrf = await axios.get(
        `${apiUrl}/auth/csrf`,
        { withCredentials: true }
      );

      const response = await axios.post(
        `${apiUrl}/auth/login`,
        { email },
        {
          withCredentials: true,
          headers: { 'X-CSRF-Token': csrf.data.csrf_token },
        }
      );

      if (response.data?.redirect_url) {
        window.location.href = response.data.redirect_url;
      } else if (response.status === 200) {
        onSuccess();
      }
    } catch (err: any) {
      setError(err.response?.data?.error || 'Login failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="login-container">
      <div className="login-card">
        <h1>Sign In</h1>
        
        <form onSubmit={handleLogin}>
          <div className="form-group">
            <label htmlFor="email">Email</label>
            <input
              id="email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
              required
            />
          </div>

          {error && <div className="error-message">{error}</div>}

          <button type="submit" disabled={loading}>
            {loading ? 'Signing in...' : 'Sign In'}
          </button>
        </form>

        <div className="divider">OR</div>

        <div className="sso-buttons">
          <button className="sso-button google" onClick={() => {
            window.location.href = `${apiUrl}/auth/sso/google`;
          }}>
            <span>Sign in with Google</span>
          </button>
          
          <button className="sso-button github" onClick={() => {
            window.location.href = `${apiUrl}/auth/sso/github`;
          }}>
            <span>Sign in with GitHub</span>
          </button>
        </div>

        <div className="form-footer">
          <p>
            Don't have an account?{' '}
            <a href="/signup" onClick={(e) => {
              e.preventDefault();
              onShowSignup();
            }}>
              Sign up
            </a>
          </p>
          <p><a href="/forgot-password">Forgot password?</a></p>
        </div>
      </div>
    </div>
  );
};

export default LoginPage;
