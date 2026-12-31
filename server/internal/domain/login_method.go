package domain

import "slices"

type LoginMethod string

const (
	LoginMethodCode              LoginMethod = "code"
	LoginMethodPasskey           LoginMethod = "passkey"
	LoginMethodAccessLink        LoginMethod = "access_link"
	LoginMethodAccessLinkCreated LoginMethod = "access_link_created"
)

func AllLoginMethods() []LoginMethod {
	return []LoginMethod{LoginMethodCode, LoginMethodPasskey, LoginMethodAccessLink, LoginMethodAccessLinkCreated}
}

func (m LoginMethod) Valid() bool { return inList(m, AllLoginMethods()) }

func (m LoginMethod) IsSignIn() bool { return m != LoginMethodAccessLinkCreated }

func JournalSignInMethods() []LoginMethod {
	return slices.DeleteFunc(AllLoginMethods(), func(method LoginMethod) bool {
		return !method.IsSignIn() || method == LoginMethodAccessLink
	})
}
