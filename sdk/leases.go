package sdk

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// LeaseRequest covers an entire project when Resource is empty. Otherwise it
// covers the named resource address. Generation is a fencing token.
type LeaseRequest struct{ Project, Resource, Owner string }
type LeaseToken struct {
	Key, Owner string
	Generation uint64
	Expires    time.Time
}

func leaseKey(project, resource string) string { return project + "\x00" + resource }
func acquire(st *State, req LeaseRequest, now time.Time, ttl time.Duration) (LeaseToken, error) {
	if req.Project == "" || req.Owner == "" || ttl <= 0 || strings.ContainsRune(req.Project, '\x00') || strings.ContainsRune(req.Resource, '\x00') {
		return LeaseToken{}, errors.New("invalid lease request")
	}
	st.Init()
	key := leaseKey(req.Project, req.Resource)
	for k, l := range st.Leases {
		if !strings.HasPrefix(k, req.Project+"\x00") || !l.Expires.After(now) {
			continue
		}
		if k == key || req.Resource == "" || k == leaseKey(req.Project, "") {
			return LeaseToken{}, ErrConflict
		}
	}
	old := st.Leases[key]
	l := Lease{Owner: req.Owner, Generation: old.Generation + 1, Expires: now.Add(ttl)}
	st.Leases[key] = l
	return LeaseToken{Key: key, Owner: l.Owner, Generation: l.Generation, Expires: l.Expires}, nil
}
func validLease(st *State, t LeaseToken, now time.Time) bool {
	l, ok := st.Leases[t.Key]
	return ok && l.Owner == t.Owner && l.Generation == t.Generation && l.Expires.After(now)
}

// AcquireLeases acquires all requested leases in one transaction or none.
func AcquireLeases(ctx context.Context, store Store, requests []LeaseRequest, now time.Time, ttl time.Duration) ([]LeaseToken, error) {
	ordered := append([]LeaseRequest(nil), requests...)
	sort.Slice(ordered, func(i, j int) bool {
		return leaseKey(ordered[i].Project, ordered[i].Resource) < leaseKey(ordered[j].Project, ordered[j].Resource)
	})
	var tokens []LeaseToken
	err := store.Update(ctx, func(st *State) error {
		for _, r := range ordered {
			t, err := acquire(st, r, now, ttl)
			if err != nil {
				return err
			}
			tokens = append(tokens, t)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tokens, nil
}
func RenewLeases(ctx context.Context, store Store, tokens []LeaseToken, now time.Time, ttl time.Duration) ([]LeaseToken, error) {
	if ttl <= 0 {
		return nil, errors.New("invalid lease duration")
	}
	result := append([]LeaseToken(nil), tokens...)
	err := store.Update(ctx, func(st *State) error {
		for _, t := range tokens {
			if !validLease(st, t, now) {
				return ErrConflict
			}
		}
		for i, t := range tokens {
			l := st.Leases[t.Key]
			l.Expires = now.Add(ttl)
			st.Leases[t.Key] = l
			result[i].Expires = l.Expires
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func ReleaseLeases(ctx context.Context, store Store, tokens []LeaseToken, now time.Time) error {
	return store.Update(ctx, func(st *State) error {
		for _, t := range tokens {
			if !validLease(st, t, now) {
				return ErrConflict
			}
		}
		for _, t := range tokens {
			l := st.Leases[t.Key]
			l.Expires = time.Time{}
			st.Leases[t.Key] = l
		}
		return nil
	})
}

// WithLeases fences a state transition against expired or superseded owners.
func WithLeases(ctx context.Context, store Store, tokens []LeaseToken, now time.Time, fn func(*State) error) error {
	return store.Update(ctx, func(st *State) error {
		for _, t := range tokens {
			if !validLease(st, t, now) {
				return ErrConflict
			}
		}
		return fn(st)
	})
}
