package domain

import "testing"

func TestRefuseOutsideInOwnerThread(t *testing.T) {
	const owner = int64(7)
	cases := []struct {
		name       string
		reservedTo int64
		entrant    OwnerThreadEntrant
		isRefused  bool
	}{
		{"a guest in an ordinary thread", 0, OwnerThreadEntrant{IsGuest: true}, false},
		{"a guest", owner, OwnerThreadEntrant{AccountID: owner, IsGuest: true}, true},
		{"an agent of someone else", owner, OwnerThreadEntrant{AccountID: 8}, true},
		{"an agent of an unknown account", owner, OwnerThreadEntrant{}, true},
		{"an agent of the owner", owner, OwnerThreadEntrant{AccountID: owner}, false},
		{"another person", owner, OwnerThreadEntrant{AccountID: 8, IsPerson: true}, false},
	}
	for _, tried := range cases {
		if refusal := RefuseOutsideInOwnerThread(tried.reservedTo, tried.entrant); (refusal != nil) != tried.isRefused {
			t.Errorf("%s: %v", tried.name, refusal)
		}
	}
}
