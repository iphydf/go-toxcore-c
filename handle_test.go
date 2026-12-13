package tox_test

import (
	"fmt"
	"testing"

	tox "github.com/TokTok/go-toxcore-c"
	"github.com/TokTok/go-toxcore-c/internal/toxtest"
)

// refuses asserts that call returns an error or panics. Stale or foreign
// handles must fail because C can reuse handle numbers.
func refuses(t *testing.T, what string, call func() error) {
	t.Helper()
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return call()
	}()
	if err == nil {
		t.Errorf("%s: no error", what)
	}
}

// sameNumber checks that C reused the number of the old handle. The tests
// need this.
func sameNumber[N comparable](t *testing.T, old, new N) {
	t.Helper()
	if old != new {
		t.Fatalf("C gave number %v, not %v again", new, old)
	}
}

func TestDeletedFriend(t *testing.T) {
	x, b, c := toxtest.New(t, nil), toxtest.New(t, nil), toxtest.New(t, nil)
	old, err := x.FriendAddNorequest(b.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Delete(); err != nil {
		t.Fatal(err)
	}
	now, err := x.FriendAddNorequest(c.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	sameNumber(t, old.Number(), now.Number())

	refuses(t, "public key", func() error {
		_, err := old.PublicKey()
		return err
	})
	refuses(t, "delete", old.Delete)
	if !now.Exists() {
		t.Error("deleting the old friend deleted the new one")
	}
}

func TestDeletedConference(t *testing.T) {
	x := toxtest.New(t, nil)
	old, err := x.ConferenceNew()
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Delete(); err != nil {
		t.Fatal(err)
	}
	now, err := x.ConferenceNew()
	if err != nil {
		t.Fatal(err)
	}
	sameNumber(t, old.Number(), now.Number())

	refuses(t, "set title", func() error { return old.SetTitle("old") })
	refuses(t, "delete", old.Delete)
}

func TestLeftGroup(t *testing.T) {
	x := toxtest.New(t, nil)
	old, err := x.GroupNew(tox.GroupPrivacyStatePrivate, "old", "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Leave(""); err != nil {
		t.Fatal(err)
	}
	// Iterate once: C removes left groups in the next iteration.
	if _, err := x.Iterate(); err != nil {
		t.Fatal(err)
	}
	now, err := x.GroupNew(tox.GroupPrivacyStatePrivate, "new", "x")
	if err != nil {
		t.Fatal(err)
	}
	sameNumber(t, old.Number(), now.Number())

	refuses(t, "name", func() error {
		_, err := old.Name()
		return err
	})
	refuses(t, "leave", func() error { return old.Leave("") })
}

func TestCancelledFile(t *testing.T) {
	t.Parallel()
	_, _, fa, _ := toxtest.Friends(t)
	old, err := fa.FileSend(tox.FileKindData, 10, nil, "old")
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Control(tox.FileControlCancel); err != nil {
		t.Fatal(err)
	}
	now, err := fa.FileSend(tox.FileKindData, 10, nil, "new")
	if err != nil {
		t.Fatal(err)
	}
	sameNumber(t, old.Number(), now.Number())

	refuses(t, "cancel", func() error { return old.Control(tox.FileControlCancel) })
}

// Friend 0 of another instance is not friend 0 of a.
func TestFriendOfAnotherTox(t *testing.T) {
	t.Parallel()
	a, b, fa, _ := toxtest.Friends(t)
	x := toxtest.New(t, nil)
	other, err := x.FriendAddNorequest(b.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	sameNumber(t, fa.Number(), other.Number())

	group, err := a.GroupNew(tox.GroupPrivacyStatePrivate, "lounge", "alice")
	if err != nil {
		t.Fatal(err)
	}
	refuses(t, "group invite", func() error { return group.InviteFriend(other) })

	conference, err := a.ConferenceNew()
	if err != nil {
		t.Fatal(err)
	}
	refuses(t, "conference invite", func() error { return conference.Invite(other) })

	// Get the invites, so b can try to accept them with the wrong friend.
	var groupInvite *tox.EventGroupInvite
	var conferenceInvite *tox.EventConferenceInvite
	if err := group.InviteFriend(fa); err != nil {
		t.Fatal(err)
	}
	if err := conference.Invite(fa); err != nil {
		t.Fatal(err)
	}
	toxtest.Run(t, []*tox.Tox{a, b}, func(_ *tox.Tox, ev tox.Event) bool {
		switch ev := ev.(type) {
		case *tox.EventGroupInvite:
			groupInvite = ev
		case *tox.EventConferenceInvite:
			conferenceInvite = ev
		}
		return groupInvite != nil && conferenceInvite != nil
	})
	notB := x.Friend(groupInvite.Friend.Number())
	refuses(t, "group invite accept", func() error {
		_, err := b.GroupInviteAccept(notB, groupInvite.InviteData, "bob", "")
		return err
	})
	refuses(t, "conference join", func() error {
		_, err := b.ConferenceJoin(notB, conferenceInvite.Cookie)
		return err
	})
}
