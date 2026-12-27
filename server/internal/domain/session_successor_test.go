package domain

import (
	"errors"
	"testing"
	"time"
)

func TestResolveLiveHandoffSuccessor(t *testing.T) {
	t.Parallel()
	endedAt := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	makeSess := func(id int64, code string, ended, hibernated bool) SessionDetail {
		var endPtr *time.Time
		if ended {
			endPtr = &endedAt
		}
		return SessionDetail{
			Session: Session{
				ID:      id,
				AgentID: 10,
				Code:    code,
				EndedAt: endPtr,
			},
			Hibernated: hibernated,
		}
	}

	t.Run("already live session returns without redirect", func(t *testing.T) {
		initial := makeSess(1, "live1", false, false)
		got, redir, ok, err := ResolveLiveHandoffSuccessor(initial, func(int64) (SessionDetail, bool, error) {
			t.Fatal("next should not be called for live session")
			return SessionDetail{}, false, nil
		})
		if err != nil || !ok || redir != nil || got.ID != 1 {
			t.Fatalf("got=(%d,%v,%v,%v), want id=1 ok=true redir=nil", got.ID, redir, ok, err)
		}
	})

	t.Run("hibernated session returns without redirect", func(t *testing.T) {
		initial := makeSess(1, "hib1", true, true)
		got, redir, ok, err := ResolveLiveHandoffSuccessor(initial, func(int64) (SessionDetail, bool, error) {
			t.Fatal("next should not be called for hibernated session")
			return SessionDetail{}, false, nil
		})
		if err != nil || !ok || redir != nil || got.ID != 1 {
			t.Fatalf("got=(%d,%v,%v,%v), want id=1 ok=true redir=nil", got.ID, redir, ok, err)
		}
	})

	t.Run("single hop to live successor", func(t *testing.T) {
		s1 := makeSess(1, "old1", true, false)
		s2 := makeSess(2, "new2", false, false)
		got, redir, ok, err := ResolveLiveHandoffSuccessor(s1, func(id int64) (SessionDetail, bool, error) {
			if id == 1 {
				return s2, true, nil
			}
			return SessionDetail{}, false, nil
		})
		if err != nil || !ok || got.ID != 2 {
			t.Fatalf("got=(%d,%v,%v), want id=2 ok=true", got.ID, ok, err)
		}
		if redir == nil || redir.FromCode != "old1" || redir.ToCode != "new2" {
			t.Fatalf("redirect = %+v, want old1->new2", redir)
		}
	})

	t.Run("multi hop to live successor", func(t *testing.T) {
		s1 := makeSess(1, "hop1", true, false)
		s2 := makeSess(2, "hop2", true, false)
		s3 := makeSess(3, "hop3", false, false)
		nextMap := map[int64]SessionDetail{1: s2, 2: s3}
		got, redir, ok, err := ResolveLiveHandoffSuccessor(s1, func(id int64) (SessionDetail, bool, error) {
			s, found := nextMap[id]
			return s, found, nil
		})
		if err != nil || !ok || got.ID != 3 {
			t.Fatalf("got=(%d,%v,%v), want id=3 ok=true", got.ID, ok, err)
		}
		if redir == nil || redir.FromCode != "hop1" || redir.ToCode != "hop3" {
			t.Fatalf("redirect = %+v, want hop1->hop3", redir)
		}
	})

	t.Run("dead end returns ok=false", func(t *testing.T) {
		s1 := makeSess(1, "dead1", true, false)
		s2 := makeSess(2, "dead2", true, false)
		nextMap := map[int64]SessionDetail{1: s2}
		_, redir, ok, err := ResolveLiveHandoffSuccessor(s1, func(id int64) (SessionDetail, bool, error) {
			s, found := nextMap[id]
			return s, found, nil
		})
		if err != nil || ok || redir != nil {
			t.Fatalf("got=(%v,%v,%v), want ok=false redir=nil err=nil", redir, ok, err)
		}
	})

	t.Run("cycle stops safely with ok=false", func(t *testing.T) {
		s1 := makeSess(1, "cyc1", true, false)
		s2 := makeSess(2, "cyc2", true, false)
		nextMap := map[int64]SessionDetail{1: s2, 2: s1}
		_, redir, ok, err := ResolveLiveHandoffSuccessor(s1, func(id int64) (SessionDetail, bool, error) {
			s, found := nextMap[id]
			return s, found, nil
		})
		if err != nil || ok || redir != nil {
			t.Fatalf("got=(%v,%v,%v), want ok=false redir=nil err=nil", redir, ok, err)
		}
	})

	t.Run("hop limit exceeded returns ok=false", func(t *testing.T) {
		s1 := makeSess(1, "lim1", true, false)
		_, redir, ok, err := ResolveLiveHandoffSuccessor(s1, func(id int64) (SessionDetail, bool, error) {
			return makeSess(id+1, "next", true, false), true, nil
		})
		if err != nil || ok || redir != nil {
			t.Fatalf("got=(%v,%v,%v), want ok=false redir=nil err=nil", redir, ok, err)
		}
	})

	t.Run("lookup error propagates", func(t *testing.T) {
		s1 := makeSess(1, "err1", true, false)
		boom := errors.New("db failure")
		_, _, ok, err := ResolveLiveHandoffSuccessor(s1, func(int64) (SessionDetail, bool, error) {
			return SessionDetail{}, false, boom
		})
		if !errors.Is(err, boom) || ok {
			t.Fatalf("got=(%v,%v), want boom", ok, err)
		}
	})
}
