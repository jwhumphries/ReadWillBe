package repository

import (
	"reflect"
	"slices"
	"testing"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func subscriptionEndpoints(t *testing.T, repo *Repo, clock string) map[uint][]string {
	t.Helper()
	users, err := repo.UsersToNotify(t.Context(), clock)
	if err != nil {
		t.Fatalf("UsersToNotify(%q): %v", clock, err)
	}
	got := map[uint][]string{}
	for _, u := range users {
		for _, s := range u.PushSubscriptions {
			got[u.ID] = append(got[u.ID], s.Endpoint)
		}
	}
	return got
}

func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}

func TestPushSubscriptionLifecycle(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	if err := repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil); err != nil {
		t.Fatalf("UpdateNotificationSettings: %v", err)
	}

	first := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	if err := repo.SaveSubscription(ctx, first); err != nil {
		t.Fatalf("SaveSubscription(first): %v", err)
	}
	again := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	if err := repo.SaveSubscription(ctx, again); err != nil {
		t.Fatalf("SaveSubscription(again): %v", err)
	}
	if again.ID != first.ID {
		t.Errorf("saving an endpoint twice keeps one row: ID = %d, want %d", again.ID, first.ID)
	}
	if err := repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/b"}); err != nil {
		t.Fatalf("SaveSubscription(b): %v", err)
	}

	count, err := repo.SubscriptionCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("SubscriptionCount: %v", err)
	}
	if count != 2 {
		t.Errorf("SubscriptionCount = %d, want 2", count)
	}
	want := []string{"https://push.example/a", "https://push.example/b"}
	if got := sorted(subscriptionEndpoints(t, repo, "07:00")[user.ID]); !slices.Equal(got, want) {
		t.Errorf("endpoints = %v, want %v in any order", got, want)
	}

	if err := repo.RemoveSubscription(ctx, user.ID, "https://push.example/a"); err != nil {
		t.Fatalf("RemoveSubscription: %v", err)
	}
	want = []string{"https://push.example/b"}
	if got := subscriptionEndpoints(t, repo, "07:00")[user.ID]; !slices.Equal(got, want) {
		t.Errorf("endpoints = %v, want %v", got, want)
	}

	if err := repo.RemoveAllSubscriptions(ctx, user.ID); err != nil {
		t.Fatalf("RemoveAllSubscriptions: %v", err)
	}
	count, err = repo.SubscriptionCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("SubscriptionCount: %v", err)
	}
	if count != 0 {
		t.Errorf("SubscriptionCount = %d, want 0", count)
	}
}

func TestSaveSubscriptionAfterUnsubscribeRestoresTheRow(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	if err := repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil); err != nil {
		t.Fatalf("UpdateNotificationSettings: %v", err)
	}
	first := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a", P256DH: "old", Auth: "old"}
	if err := repo.SaveSubscription(ctx, first); err != nil {
		t.Fatalf("SaveSubscription(first): %v", err)
	}
	if err := repo.RemoveSubscription(ctx, user.ID, "https://push.example/a"); err != nil {
		t.Fatalf("RemoveSubscription: %v", err)
	}

	again := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a", P256DH: "new", Auth: "new"}
	if err := repo.SaveSubscription(ctx, again); err != nil {
		t.Fatalf("SaveSubscription(again): %v", err)
	}

	if again.ID != first.ID {
		t.Errorf("ID = %d, want %d", again.ID, first.ID)
	}
	if again.DeletedAt != nil {
		t.Errorf("DeletedAt = %v, want nil", again.DeletedAt)
	}
	users, err := repo.UsersToNotify(ctx, "07:00")
	if err != nil {
		t.Fatalf("UsersToNotify: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("len(users) = %d, want 1", len(users))
	}
	if len(users[0].PushSubscriptions) != 1 {
		t.Fatalf("len(PushSubscriptions) = %d, want 1", len(users[0].PushSubscriptions))
	}
	if got := users[0].PushSubscriptions[0].P256DH; got != "new" {
		t.Errorf("P256DH = %q, want %q", got, "new")
	}
	if got := users[0].PushSubscriptions[0].Auth; got != "new" {
		t.Errorf("Auth = %q, want %q", got, "new")
	}
}

func TestSaveSubscriptionAfterRemoveAllAndDelete(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	sub := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	if err := repo.SaveSubscription(ctx, sub); err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}

	if err := repo.RemoveAllSubscriptions(ctx, user.ID); err != nil {
		t.Fatalf("RemoveAllSubscriptions: %v", err)
	}
	if err := repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}); err != nil {
		t.Fatalf("SaveSubscription after RemoveAll: %v", err)
	}
	if err := repo.DeleteSubscription(ctx, sub.ID); err != nil {
		t.Fatalf("DeleteSubscription: %v", err)
	}
	if err := repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}); err != nil {
		t.Fatalf("SaveSubscription after Delete: %v", err)
	}

	count, err := repo.SubscriptionCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("SubscriptionCount: %v", err)
	}
	if count != 1 {
		t.Errorf("SubscriptionCount = %d, want 1", count)
	}
}

func TestSaveSubscriptionMovesEndpointToNewUser(t *testing.T) {
	for name, unsubscribeFirst := range map[string]bool{"live": false, "unsubscribed": true} {
		t.Run(name, func(t *testing.T) {
			repo := testRepo(t)
			ctx := t.Context()
			user := createUser(t, repo, "reader@example.com")
			other := createUser(t, repo, "other@example.com")
			for _, u := range []*model.User{user, other} {
				if err := repo.UpdateNotificationSettings(ctx, u.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil); err != nil {
					t.Fatalf("UpdateNotificationSettings(%s): %v", u.Email, err)
				}
			}
			if err := repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}); err != nil {
				t.Fatalf("SaveSubscription(user): %v", err)
			}
			if unsubscribeFirst {
				if err := repo.RemoveSubscription(ctx, user.ID, "https://push.example/a"); err != nil {
					t.Fatalf("RemoveSubscription: %v", err)
				}
			}

			if err := repo.SaveSubscription(ctx, &model.PushSubscription{UserID: other.ID, Endpoint: "https://push.example/a"}); err != nil {
				t.Fatalf("SaveSubscription(other): %v", err)
			}

			want := map[uint][]string{other.ID: {"https://push.example/a"}}
			if got := subscriptionEndpoints(t, repo, "07:00"); !reflect.DeepEqual(got, want) {
				t.Errorf("endpoints = %v, want %v", got, want)
			}
		})
	}
}

func TestDeleteSubscription(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	sub := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	if err := repo.SaveSubscription(ctx, sub); err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}

	if err := repo.DeleteSubscription(ctx, sub.ID); err != nil {
		t.Fatalf("DeleteSubscription: %v", err)
	}

	count, err := repo.SubscriptionCount(ctx, user.ID)
	if err != nil {
		t.Fatalf("SubscriptionCount: %v", err)
	}
	if count != 0 {
		t.Errorf("SubscriptionCount = %d, want 0", count)
	}
}

func TestUsersToNotifyMatchesEitherChannelAtClock(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	pushUser := createUser(t, repo, "push@example.com")
	emailUser := createUser(t, repo, "email@example.com")
	disabled := createUser(t, repo, "off@example.com")
	if err := repo.UpdateNotificationSettings(ctx, pushUser.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil); err != nil {
		t.Fatalf("UpdateNotificationSettings(push): %v", err)
	}
	if err := repo.UpdateNotificationSettings(ctx, emailUser.ID, nil, &EmailSettings{Enabled: true, Time: "07:00"}); err != nil {
		t.Fatalf("UpdateNotificationSettings(email): %v", err)
	}
	if err := repo.UpdateNotificationSettings(ctx, disabled.ID, &PushSettings{Time: "07:00"}, &EmailSettings{Time: "07:00"}); err != nil {
		t.Fatalf("UpdateNotificationSettings(disabled): %v", err)
	}

	users, err := repo.UsersToNotify(ctx, "07:00")
	if err != nil {
		t.Fatalf("UsersToNotify: %v", err)
	}
	var emails []string
	for _, u := range users {
		emails = append(emails, u.Email)
	}
	want := []string{"email@example.com", "push@example.com"}
	if got := sorted(emails); !slices.Equal(got, want) {
		t.Errorf("users to notify = %v, want %v in any order", got, want)
	}

	users, err = repo.UsersToNotify(ctx, "08:00")
	if err != nil {
		t.Fatalf("UsersToNotify: %v", err)
	}
	if len(users) != 0 {
		t.Errorf("len(users) at 08:00 = %d, want 0", len(users))
	}
}
