package api_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/notifications"
	"montra/backend/internal/testutil/apitest"
)

// fcmStandIn is a local stand-in for the FCM HTTP v1 API: it hands out an
// OAuth access token for the service-account JWT grant and records every
// `messages:send` request, answering with scripted statuses (200 once the
// script ends). A 404 answer carries FCM's UNREGISTERED error detail.
type fcmStandIn struct {
	mu       sync.Mutex
	statuses []int
	tokens   int
	sent     []fcmSend
}

type fcmSend struct {
	authorization string
	message       map[string]any
}

func (f *fcmStandIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/token" {
		f.tokens++
		_, _ = io.WriteString(w, `{"access_token":"fcm-at","expires_in":3600}`)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var envelope struct {
		Message map[string]any `json:"message"`
	}
	_ = json.Unmarshal(body, &envelope)
	f.sent = append(f.sent, fcmSend{authorization: r.Header.Get("Authorization"), message: envelope.Message})
	status := http.StatusOK
	if len(f.statuses) > 0 {
		status, f.statuses = f.statuses[0], f.statuses[1:]
	}
	w.WriteHeader(status)
	switch status {
	case http.StatusOK:
		_, _ = io.WriteString(w, `{"name":"projects/montra-test/messages/1"}`)
	case http.StatusNotFound:
		_, _ = io.WriteString(w, `{"error":{"code":404,"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`)
	}
}

func (f *fcmStandIn) script(statuses ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statuses = append(f.statuses, statuses...)
}

func (f *fcmStandIn) requests() []fcmSend {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fcmSend(nil), f.sent...)
}

// fakeFCM points the worker's FCM sender at the stand-in with a throwaway
// service-account key (the real one is the owner's; docs/DEPLOYMENT.md).
func fakeFCM(t *testing.T, s *apitest.Server) *fcmStandIn {
	t.Helper()
	stand := &fcmStandIn{}
	srv := httptest.NewServer(stand)
	t.Cleanup(srv.Close)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	file := filepath.Join(t.TempDir(), "fcm-service-account.json")
	sa, _ := json.Marshal(map[string]string{"client_email": "push@montra-test.iam.gserviceaccount.com", "token_uri": srv.URL + "/token",
		"project_id": "montra-test", "private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	if err := os.WriteFile(file, sa, 0o600); err != nil {
		t.Fatal(err)
	}
	fcm, err := notifications.NewFCM("montra-test", file, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	s.WorkerSvcs.Notify.FCM = fcm
	s.Svcs.Notify.FCM = fcm
	return stand
}

func dataOf(t *testing.T, send fcmSend) map[string]string {
	t.Helper()
	out := map[string]string{}
	data, _ := send.message["data"].(map[string]any)
	for k, v := range data {
		out[k], _ = v.(string)
	}
	return out
}

// MOB-005: a phone registers its FCM token for the session; a notification
// in a category whose push channel is on becomes one `notifications.deliver`
// job that posts to FCM with identifiers only (`notification_id`,
// `deep_link`), a per-category collapse key and the app's Android channel.
// Push off for a category creates no push delivery. An UNREGISTERED token
// disables the endpoint and the person is told in the app; quiet hours hold
// push like email.
func TestFCMDeliveryThroughTheWorker(t *testing.T) {
	s := apitest.New(t, nil)
	fcm := fakeFCM(t, s)

	// Without credentials the server says so; with them it offers FCM.
	addr := s.Register(t, "fcm.phone")
	phone, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	cfg := phone.Do(t, http.MethodGet, "/notifications/push-config", nil).Expect(t, http.StatusOK).Data()
	if cfg["fcm"].(map[string]any)["available"] != true {
		t.Fatalf("push-config: %v", cfg)
	}

	// Registration: kind fcm with the token and a device label; the list
	// shows the device for this session, never the token.
	phone.Do(t, http.MethodPost, "/me/push-endpoints", map[string]any{"kind": "fcm", "device_label": "Google Pixel 8 (Montra 1.0.0+1)"}).
		Expect(t, http.StatusUnprocessableEntity)
	const token = "fcm-registration-token-abc123"
	epID := phone.Do(t, http.MethodPost, "/me/push-endpoints", map[string]any{"kind": "fcm", "token": token, "device_label": "Google Pixel 8 (Montra 1.0.0+1)"}).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	list := phone.Do(t, http.MethodGet, "/me/push-endpoints", nil).Expect(t, http.StatusOK).List()
	if len(list) != 1 {
		t.Fatalf("endpoints: %v", list)
	}
	ep := list[0].(map[string]any)
	if ep["id"] != epID || ep["kind"] != "fcm" || ep["device_label"] != "Google Pixel 8 (Montra 1.0.0+1)" || ep["current_session"] != true || ep["disabled_at"] != nil {
		t.Fatalf("endpoint: %v", ep)
	}
	if n := workerCount(t, s, `select count(*) from push_endpoints where id = $1 and position($2 in encode(subscription_ciphertext, 'escape')) > 0`, epID, token); n != 0 {
		t.Fatal("token stored in clear")
	}

	// Preference on (explicitly) → one push delivery → one FCM request.
	phone.Do(t, http.MethodPatch, "/notifications/preferences", map[string]any{"items": []any{
		map[string]any{"category": "goal", "channel": "push", "enabled": true}}}).Expect(t, http.StatusOK)
	n1 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "Goal milestone reached",
		Body: "You are halfway to a goal.", DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	reqs := fcm.requests()
	if len(reqs) != 1 {
		t.Fatalf("FCM requests: %d", len(reqs))
	}
	if reqs[0].authorization != "Bearer fcm-at" || reqs[0].message["token"] != token {
		t.Fatalf("send: %v", reqs[0])
	}
	data := dataOf(t, reqs[0])
	if data["notification_id"] != n1.String() || data["deep_link"] != "/goals" || data["category"] != "goal" {
		t.Fatalf("data payload: %v", data)
	}
	if _, has := data["title"]; has {
		t.Fatal("data must carry identifiers only")
	}
	android := reqs[0].message["android"].(map[string]any)
	if android["collapse_key"] != "montra.goal" || android["priority"] != "NORMAL" ||
		android["notification"].(map[string]any)["channel_id"] != notifications.AndroidChannelID {
		t.Fatalf("android options: %v", android)
	}
	apns := reqs[0].message["apns"].(map[string]any)["headers"].(map[string]any)
	if apns["apns-collapse-id"] != "montra.goal" || apns["apns-priority"] != "5" {
		t.Fatalf("apns headers: %v", apns)
	}
	notification := reqs[0].message["notification"].(map[string]any)
	if notification["title"] != "Goal milestone reached" || notification["body"] != "You are halfway to a goal." {
		t.Fatalf("notification: %v", notification)
	}
	if st, _ := deliveryOf(t, s, n1, "push"); st != "sent" {
		t.Fatalf("delivery: %s", st)
	}
	if n := workerCount(t, s, `select count(*) from push_endpoints where id = $1 and last_used_at is not null and failure_count = 0`, epID); n != 1 {
		t.Fatal("last_used_at not recorded")
	}

	// High priority is urgent on both platforms.
	n2 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.deadline", Title: "Goal deadline tomorrow",
		Body: "A goal is due tomorrow.", DeepLink: "/goals", Priority: "high"})
	s.RunJobs(t)
	reqs = fcm.requests()
	if len(reqs) != 2 || reqs[1].message["android"].(map[string]any)["priority"] != "HIGH" ||
		reqs[1].message["apns"].(map[string]any)["headers"].(map[string]any)["apns-priority"] != "10" {
		t.Fatalf("high priority: %v", reqs)
	}
	if st, _ := deliveryOf(t, s, n2, "push"); st != "sent" {
		t.Fatalf("delivery: %s", st)
	}

	// Push off for a category: no push delivery is created at all.
	phone.Do(t, http.MethodPatch, "/notifications/preferences", map[string]any{"items": []any{
		map[string]any{"category": "bill", "channel": "push", "enabled": false}}}).Expect(t, http.StatusOK)
	n3 := notify(t, s, notifications.Notification{UserID: uid, Category: "bill", EventType: "bill.due", Title: "A bill is due soon",
		Body: "Open Bills.", DeepLink: "/planning/bills", Priority: "normal"})
	s.RunJobs(t)
	if st, _ := deliveryOf(t, s, n3, "push"); st != "none" || len(fcm.requests()) != 2 {
		t.Fatalf("push off: %s, %d requests", st, len(fcm.requests()))
	}

	// Quiet hours hold push (not security): the delivery stays pending,
	// scheduled for when they end, and FCM receives nothing.
	phone.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"timezone": "UTC", "quiet_hours_enabled": true,
		"quiet_hours_start": time.Now().UTC().Add(-time.Hour).Format("15:04"), "quiet_hours_end": time.Now().UTC().Add(2 * time.Hour).Format("15:04")}).
		Expect(t, http.StatusOK)
	n4 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "Quiet milestone",
		Body: "Later.", DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	if st, _ := deliveryOf(t, s, n4, "push"); st != "pending" || len(fcm.requests()) != 2 {
		t.Fatalf("quiet hours: %s, %d requests", st, len(fcm.requests()))
	}
	if n := workerCount(t, s, `select count(*) from notification_deliveries where notification_id = $1 and channel = 'push' and scheduled_for > now()`, n4); n != 1 {
		t.Fatal("quiet-hours delivery not rescheduled")
	}
	sec := notify(t, s, notifications.Notification{UserID: uid, Category: "security", EventType: "security.new_sign_in", Title: "New sign-in",
		Body: "A new device signed in.", DeepLink: "/settings/security", Priority: "high"})
	s.RunJobs(t)
	if st, _ := deliveryOf(t, s, sec, "push"); st != "sent" || len(fcm.requests()) != 3 {
		t.Fatalf("security during quiet hours: %s, %d requests", st, len(fcm.requests()))
	}
	phone.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"quiet_hours_enabled": false}).Expect(t, http.StatusOK)

	// A transient FCM failure is retried on the next run.
	fcm.script(http.StatusServiceUnavailable)
	n5 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "Retried milestone",
		Body: "x", DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	if st, _ := deliveryOf(t, s, n5, "push"); st != "sent" || len(fcm.requests()) != 5 {
		t.Fatalf("retry: %s after %d requests", st, len(fcm.requests()))
	}

	// UNREGISTERED: the endpoint is disabled, later notifications skip it,
	// and the person gets an in-app notice pointing at the settings.
	fcm.script(http.StatusNotFound)
	n6 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "Gone milestone",
		Body: "x", DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	if st, reason := deliveryOf(t, s, n6, "push"); st != "skipped" || reason != "endpoint_gone" {
		t.Fatalf("gone: %s/%s", st, reason)
	}
	list = phone.Do(t, http.MethodGet, "/me/push-endpoints", nil).Expect(t, http.StatusOK).List()
	if len(list) != 1 || list[0].(map[string]any)["disabled_at"] == nil {
		t.Fatalf("endpoint not disabled: %v", list)
	}
	notices := phone.Do(t, http.MethodGet, "/notifications?category=system", nil).Expect(t, http.StatusOK).List()
	if len(notices) != 1 {
		t.Fatalf("in-app notices: %v", notices)
	}
	notice := notices[0].(map[string]any)
	if notice["event_type"] != "push.device_unregistered" || notice["deep_link"] != "/settings/notifications" ||
		notice["title"] != "Phone notifications stopped on a device" {
		t.Fatalf("notice: %v", notice)
	}
	if body, _ := notice["body"].(string); body == "" || !strings.Contains(body, "Google Pixel 8 (Montra 1.0.0+1)") || !strings.Contains(body, "Settings → Notifications") {
		t.Fatalf("notice body: %v", notice["body"])
	}
	if ch := workerCount(t, s, `select count(*) from notification_deliveries d join notifications n on n.id = d.notification_id
		where n.user_id = $1 and n.event_type = 'push.device_unregistered'`, uid); ch != 0 {
		t.Fatal("the notice must stay in the app (no email or push delivery)")
	}
	n7 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "After gone",
		Body: "x", DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	if st, _ := deliveryOf(t, s, n7, "push"); st != "none" || len(fcm.requests()) != 6 {
		t.Fatalf("after gone: %s, %d requests", st, len(fcm.requests()))
	}

	// Registering the same token again (the app turned push back on)
	// resumes delivery with a fresh endpoint, and the notice is not
	// repeated for the old one.
	epID2 := phone.Do(t, http.MethodPost, "/me/push-endpoints", map[string]any{"kind": "fcm", "token": token, "device_label": "Google Pixel 8 (Montra 1.0.0+1)"}).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	if epID2 == epID {
		t.Fatal("re-registration must replace the disabled endpoint")
	}
	n8 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "Back",
		Body: "x", DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	if st, _ := deliveryOf(t, s, n8, "push"); st != "sent" || len(fcm.requests()) != 7 {
		t.Fatalf("after re-registration: %s, %d requests", st, len(fcm.requests()))
	}

	// Signing out removes the session's endpoint: nothing is sent afterwards.
	phone.Do(t, http.MethodPost, "/auth/logout", nil).Expect(t, http.StatusOK)
	n9 := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "Signed out",
		Body: "x", DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	if st, _ := deliveryOf(t, s, n9, "push"); st != "none" || len(fcm.requests()) != 7 {
		t.Fatalf("after sign-out: %s, %d requests", st, len(fcm.requests()))
	}
	if n := workerCount(t, s, `select count(*) from push_endpoints where user_id = $1`, uid); n != 0 {
		t.Fatalf("endpoints left after sign-out: %d", n)
	}
}

// Without FCM credentials a push delivery is recorded as skipped
// (not_configured) and the config says so, so the app can be honest.
func TestFCMNotConfiguredIsRecorded(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "fcm.none")
	phone, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	cfg := phone.Do(t, http.MethodGet, "/notifications/push-config", nil).Expect(t, http.StatusOK).Data()
	if cfg["fcm"].(map[string]any)["available"] != false {
		t.Fatalf("push-config: %v", cfg)
	}
	phone.Do(t, http.MethodPost, "/me/push-endpoints", map[string]any{"kind": "fcm", "token": "fcm-token-not-configured-0001", "device_label": "Phone"}).Expect(t, http.StatusCreated)
	n := notify(t, s, notifications.Notification{UserID: uid, Category: "goal", EventType: "goal.milestone", Title: "Milestone", Body: "x",
		DeepLink: "/goals", Priority: "normal"})
	s.RunJobs(t)
	if st, reason := deliveryOf(t, s, n, "push"); st != "skipped" || reason != "not_configured" {
		t.Fatalf("delivery: %s/%s", st, reason)
	}
	ctx := context.Background()
	var attempts int
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select attempts from notification_deliveries where notification_id = $1 and channel = 'push'`, n).Scan(&attempts)
	}); err != nil || attempts != 1 {
		t.Fatalf("attempts = %d (%v)", attempts, err)
	}
}
