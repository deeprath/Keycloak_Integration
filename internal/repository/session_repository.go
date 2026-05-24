package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"keycloak-auth-backend/internal/entity"
)

type SessionRepository struct {
	client *redis.Client
	ttl    time.Duration
}

func NewSessionRepository(client *redis.Client, ttl time.Duration) *SessionRepository {
	return &SessionRepository{
		client: client,
		ttl:    ttl,
	}
}

func (r *SessionRepository) Create(ctx context.Context, session *entity.Session) error {
	key := fmt.Sprintf("session:%s", session.ID)
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	return r.client.Set(ctx, key, data, r.ttl).Err()
}

func (r *SessionRepository) Get(ctx context.Context, sessionID string) (*entity.Session, error) {
	key := fmt.Sprintf("session:%s", sessionID)
	data, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, fmt.Errorf("session not found")
		}
		return nil, err
	}

	var session entity.Session
	if err := json.Unmarshal([]byte(data), &session); err != nil {
		return nil, err
	}

	return &session, nil
}

func (r *SessionRepository) Update(ctx context.Context, session *entity.Session) error {
	key := fmt.Sprintf("session:%s", session.ID)
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}

	ttl := r.client.TTL(ctx, key).Val()
	if ttl > 0 {
		return r.client.Set(ctx, key, data, ttl).Err()
	}

	return r.client.Set(ctx, key, data, r.ttl).Err()
}

func (r *SessionRepository) Delete(ctx context.Context, sessionID string) error {
	key := fmt.Sprintf("session:%s", sessionID)
	return r.client.Del(ctx, key).Err()
}

func (r *SessionRepository) GetUserSessions(ctx context.Context, userID string) ([]*entity.Session, error) {
	pattern := fmt.Sprintf("session:*")
	iter := r.client.Scan(ctx, 0, pattern, 100).Iterator()

	var sessions []*entity.Session

	for iter.Next(ctx) {
		key := iter.Val()
		data, err := r.client.Get(ctx, key).Result()
		if err != nil {
			continue
		}

		var session entity.Session
		if err := json.Unmarshal([]byte(data), &session); err != nil {
			continue
		}

		if session.UserID == userID {
			sessions = append(sessions, &session)
		}
	}

	if err := iter.Err(); err != nil {
		return nil, err
	}

	return sessions, nil
}

func (r *SessionRepository) IncrementFailedLogin(ctx context.Context, email string) error {
	key := fmt.Sprintf("failed_login:%s", email)
	r.client.Incr(ctx, key)
	r.client.Expire(ctx, key, 15*time.Minute)
	return nil
}

func (r *SessionRepository) GetFailedLoginCount(ctx context.Context, email string) (int64, error) {
	key := fmt.Sprintf("failed_login:%s", email)
	return r.client.Get(ctx, key).Int64()
}

func (r *SessionRepository) ClearFailedLogins(ctx context.Context, email string) error {
	key := fmt.Sprintf("failed_login:%s", email)
	return r.client.Del(ctx, key).Err()
}

func (r *SessionRepository) StoreAuthState(ctx context.Context, state *entity.AuthState) error {
	key := fmt.Sprintf("auth_state:%s", state.State)
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}

	return r.client.Set(ctx, key, data, 10*time.Minute).Err()
}

func (r *SessionRepository) GetAuthState(ctx context.Context, state string) (*entity.AuthState, error) {
	key := fmt.Sprintf("auth_state:%s", state)
	data, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, fmt.Errorf("auth state not found")
		}
		return nil, err
	}

	var authState entity.AuthState
	if err := json.Unmarshal([]byte(data), &authState); err != nil {
		return nil, err
	}

	return &authState, nil
}

func (r *SessionRepository) DeleteAuthState(ctx context.Context, state string) error {
	key := fmt.Sprintf("auth_state:%s", state)
	return r.client.Del(ctx, key).Err()
}
