package identity

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }

func newSvc(t *testing.T) (*Service, *fakeClock) {
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeClock{time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	return &Service{DB: db, Clock: c}, c
}

// spec: ACC-010
func TestOwnerPasswordMinimum(t *testing.T) {
	s, _ := newSvc(t)
	ctx := context.Background()
	if err := s.SetOwner(ctx, "Ada", "short"); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("short password accepted: %v", err)
	}
	if err := s.SetOwner(ctx, "Ada", "12345678"); err != nil {
		t.Fatal(err)
	}
	us, _ := s.ListUsers(ctx)
	if len(us) != 1 || us[0].Role != RoleOwner {
		t.Fatalf("users: %+v", us)
	}
	if _, err := s.Login(ctx, "ada", "12345678", "192.168.1.20"); err != nil {
		t.Fatal(err)
	}
}

// spec: ACC-020
func TestLockoutAfterFiveFailures(t *testing.T) {
	s, c := newSvc(t)
	ctx := context.Background()
	s.SetOwner(ctx, "Ada", "correct horse")
	for range 5 {
		if _, err := s.Login(ctx, "Ada", "wrong", "192.168.1.20"); !errors.Is(err, platform.ErrUnauthorized) {
			t.Fatal(err)
		}
	}
	if _, err := s.Login(ctx, "Ada", "correct horse", "192.168.1.20"); !errors.Is(err, platform.ErrLocked) {
		t.Fatalf("not locked: %v", err)
	}
	c.t = c.t.Add(16 * time.Minute)
	if _, err := s.Login(ctx, "Ada", "correct horse", "192.168.1.20"); err != nil {
		t.Fatalf("still locked: %v", err)
	}
}

// spec: ACC-030
func TestResetEndsSessionsKeepsPhones(t *testing.T) {
	s, _ := newSvc(t)
	ctx := context.Background()
	s.SetOwner(ctx, "Ada", "first password")
	sess, _ := s.Login(ctx, "Ada", "first password", "192.168.1.20")
	us, _ := s.ListUsers(ctx)
	code, _, _ := s.CreatePairingCode(ctx, us[0].ID)
	p, err := s.Pair(ctx, code, "Pixel")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetOwner(ctx, "", "second password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SessionActor(ctx, sess.Token); err == nil {
		t.Error("session survived reset")
	}
	if _, err := s.Login(ctx, "Ada", "first password", "192.168.1.20"); err == nil {
		t.Error("old password works")
	}
	if _, err := s.DeviceActor(ctx, p.Token); err != nil {
		t.Error("phone unpaired by reset")
	}
}

// spec: ACC-050, ACC-060, ACC-080
func TestPairingCodeOnceAndExpiry(t *testing.T) {
	s, c := newSvc(t)
	ctx := context.Background()
	u, _ := s.CreateUser(ctx, UserInput{Role: new("member"), Name: new("Anna")})
	code, _, _ := s.CreatePairingCode(ctx, u.ID)
	p1, err := s.Pair(ctx, code, "A")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pair(ctx, code, "B"); err == nil {
		t.Error("code used twice")
	}
	code2, _, _ := s.CreatePairingCode(ctx, u.ID)
	c.t = c.t.Add(11 * time.Minute)
	if _, err := s.Pair(ctx, code2, "B"); err == nil {
		t.Error("expired code accepted")
	}
	code3, _, _ := s.CreatePairingCode(ctx, u.ID)
	p2, err := s.Pair(ctx, code3, "C")
	if err != nil {
		t.Fatal(err)
	}
	if len(p1.Token) != 64 {
		t.Error("token is not 256 bits")
	}
	devs, _ := s.ListDevices(ctx)
	if len(devs) != 2 {
		t.Fatalf("want 2 devices, got %d", len(devs))
	}
	if err := s.Unpair(ctx, p1.DeviceID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeviceActor(ctx, p1.Token); err == nil {
		t.Error("unpaired phone still accepted")
	}
	if err := s.RemoveUser(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeviceActor(ctx, p2.Token); err == nil {
		t.Error("removing account kept phone paired")
	}
}

// spec: ACC-040 (guest accounts withdrawn, FAM-030/FAM-060)
func TestOnlyFamilyMembersCanBeAdded(t *testing.T) {
	s, _ := newSvc(t)
	ctx := context.Background()
	if _, err := s.CreateUser(ctx, UserInput{Role: new("guest"), Name: new("Ola")}); err == nil {
		t.Fatal("guest account created")
	}
	if _, err := s.CreateUser(ctx, UserInput{Name: new(" ")}); err == nil {
		t.Fatal("member without name accepted")
	}
	u, err := s.CreateUser(ctx, UserInput{Name: new("Ola")})
	if err != nil || u.Role != RoleMember {
		t.Fatalf("default role: %v %+v", err, u)
	}
}

// spec: ACC-070
func TestLastUsedToTheMinute(t *testing.T) {
	s, c := newSvc(t)
	ctx := context.Background()
	u, _ := s.CreateUser(ctx, UserInput{Role: new("member"), Name: new("Anna")})
	code, _, _ := s.CreatePairingCode(ctx, u.ID)
	p, _ := s.Pair(ctx, code, "A")
	c.t = c.t.Add(3*time.Minute + 20*time.Second)
	s.DeviceActor(ctx, p.Token)
	devs, _ := s.ListDevices(ctx)
	if devs[0].LastUsedAt != storage.Now(time.Date(2026, 12, 5, 10, 3, 0, 0, time.UTC)) {
		t.Errorf("last used %s", devs[0].LastUsedAt)
	}
}

func TestParallelLoginsCannotSkipLockout(t *testing.T) { // ACC-020
	s, _ := newSvc(t)
	ctx := context.Background()
	if err := s.SetOwner(ctx, "Ada", "correct horse"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	wrong := 0
	for range 20 {
		wg.Go(func() {
			_, err := s.Login(ctx, "Ada", "wrong password", "192.168.1.20")
			var pe *platform.Error
			if errors.As(err, &pe) && pe.Code == "bad_login" {
				mu.Lock()
				wrong++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if wrong > MaxFailures {
		t.Errorf("%d password checks ran, want at most %d before the lockout", wrong, MaxFailures)
	}
}

// spec: ACC-020
func TestLockoutAcrossDevices(t *testing.T) {
	s, _ := newSvc(t)
	ctx := context.Background()
	if err := s.SetOwner(ctx, "Ada", "correct horse"); err != nil {
		t.Fatal(err)
	}
	for i := range MaxAllFailures {
		if _, err := s.Login(ctx, "Ada", "wrong", fmt.Sprintf("192.168.1.%d", i)); !errors.Is(err, platform.ErrUnauthorized) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := s.Login(ctx, "Ada", "correct horse", "192.168.1.200"); !errors.Is(err, platform.ErrLocked) {
		t.Errorf("many devices guessing: %v, want locked", err)
	}
}
