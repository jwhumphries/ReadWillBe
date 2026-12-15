package repository

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jwhumphries/readwillbe/internal/model"
)

func subscriptionEndpoints(t *testing.T, repo *Repo, clock string) map[uint][]string {
	t.Helper()
	users, err := repo.UsersToNotify(t.Context(), clock)
	require.NoError(t, err)
	got := map[uint][]string{}
	for _, u := range users {
		for _, s := range u.PushSubscriptions {
			got[u.ID] = append(got[u.ID], s.Endpoint)
		}
	}
	return got
}

func TestPushSubscriptionLifecycle(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	require.NoError(t, repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil))

	first := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	require.NoError(t, repo.SaveSubscription(ctx, first))
	again := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	require.NoError(t, repo.SaveSubscription(ctx, again))
	assert.Equal(t, first.ID, again.ID, "saving an endpoint twice keeps one row")
	require.NoError(t, repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/b"}))

	count, err := repo.SubscriptionCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)
	assert.ElementsMatch(t, []string{"https://push.example/a", "https://push.example/b"}, subscriptionEndpoints(t, repo, "07:00")[user.ID])

	require.NoError(t, repo.RemoveSubscription(ctx, user.ID, "https://push.example/a"))
	assert.Equal(t, []string{"https://push.example/b"}, subscriptionEndpoints(t, repo, "07:00")[user.ID])

	require.NoError(t, repo.RemoveAllSubscriptions(ctx, user.ID))
	count, err = repo.SubscriptionCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Zero(t, count)
}

func TestSaveSubscriptionAfterUnsubscribeRestoresTheRow(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	require.NoError(t, repo.UpdateNotificationSettings(ctx, user.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil))
	first := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a", P256DH: "old", Auth: "old"}
	require.NoError(t, repo.SaveSubscription(ctx, first))
	require.NoError(t, repo.RemoveSubscription(ctx, user.ID, "https://push.example/a"))

	again := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a", P256DH: "new", Auth: "new"}
	require.NoError(t, repo.SaveSubscription(ctx, again))

	assert.Equal(t, first.ID, again.ID)
	assert.Nil(t, again.DeletedAt)
	users, err := repo.UsersToNotify(ctx, "07:00")
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.Len(t, users[0].PushSubscriptions, 1)
	assert.Equal(t, "new", users[0].PushSubscriptions[0].P256DH)
	assert.Equal(t, "new", users[0].PushSubscriptions[0].Auth)
}

func TestSaveSubscriptionAfterRemoveAllAndDelete(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	sub := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	require.NoError(t, repo.SaveSubscription(ctx, sub))

	require.NoError(t, repo.RemoveAllSubscriptions(ctx, user.ID))
	require.NoError(t, repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}))
	require.NoError(t, repo.DeleteSubscription(ctx, sub.ID))
	require.NoError(t, repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}))

	count, err := repo.SubscriptionCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}

func TestSaveSubscriptionMovesEndpointToNewUser(t *testing.T) {
	for name, unsubscribeFirst := range map[string]bool{"live": false, "unsubscribed": true} {
		t.Run(name, func(t *testing.T) {
			repo := testRepo(t)
			ctx := t.Context()
			user := createUser(t, repo, "reader@example.com")
			other := createUser(t, repo, "other@example.com")
			for _, u := range []*model.User{user, other} {
				require.NoError(t, repo.UpdateNotificationSettings(ctx, u.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil))
			}
			require.NoError(t, repo.SaveSubscription(ctx, &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}))
			if unsubscribeFirst {
				require.NoError(t, repo.RemoveSubscription(ctx, user.ID, "https://push.example/a"))
			}

			require.NoError(t, repo.SaveSubscription(ctx, &model.PushSubscription{UserID: other.ID, Endpoint: "https://push.example/a"}))

			assert.Equal(t, map[uint][]string{other.ID: {"https://push.example/a"}}, subscriptionEndpoints(t, repo, "07:00"))
		})
	}
}

func TestDeleteSubscription(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	user := createUser(t, repo, "reader@example.com")
	sub := &model.PushSubscription{UserID: user.ID, Endpoint: "https://push.example/a"}
	require.NoError(t, repo.SaveSubscription(ctx, sub))

	require.NoError(t, repo.DeleteSubscription(ctx, sub.ID))

	count, err := repo.SubscriptionCount(ctx, user.ID)
	require.NoError(t, err)
	assert.Zero(t, count)
}

func TestUsersToNotifyMatchesEitherChannelAtClock(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()
	pushUser := createUser(t, repo, "push@example.com")
	emailUser := createUser(t, repo, "email@example.com")
	disabled := createUser(t, repo, "off@example.com")
	require.NoError(t, repo.UpdateNotificationSettings(ctx, pushUser.ID, &PushSettings{Enabled: true, Time: "07:00"}, nil))
	require.NoError(t, repo.UpdateNotificationSettings(ctx, emailUser.ID, nil, &EmailSettings{Enabled: true, Time: "07:00"}))
	require.NoError(t, repo.UpdateNotificationSettings(ctx, disabled.ID, &PushSettings{Time: "07:00"}, &EmailSettings{Time: "07:00"}))

	users, err := repo.UsersToNotify(ctx, "07:00")
	require.NoError(t, err)
	var emails []string
	for _, u := range users {
		emails = append(emails, u.Email)
	}
	assert.ElementsMatch(t, []string{"push@example.com", "email@example.com"}, emails)

	users, err = repo.UsersToNotify(ctx, "08:00")
	require.NoError(t, err)
	assert.Empty(t, users)
}
