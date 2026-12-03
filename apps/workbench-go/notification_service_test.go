package main

import (
	"context"
	"errors"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type fakeNotificationCenter struct {
	checkResult   bool
	checkErr      error
	requestResult bool
	requestErr    error
	categories    []notifications.NotificationCategory
	sent          []notifications.NotificationOptions
	registerErr   error
	sendErr       error
}

func (f *fakeNotificationCenter) CheckNotificationAuthorization() (bool, error) {
	return f.checkResult, f.checkErr
}

func (f *fakeNotificationCenter) RequestNotificationAuthorization() (bool, error) {
	return f.requestResult, f.requestErr
}

func (f *fakeNotificationCenter) RegisterNotificationCategory(category notifications.NotificationCategory) error {
	f.categories = append(f.categories, category)
	return f.registerErr
}

func (f *fakeNotificationCenter) SendNotificationWithActions(options notifications.NotificationOptions) error {
	f.sent = append(f.sent, options)
	return f.sendErr
}

func TestSendSystemNotificationRejectsEmptyTitle(t *testing.T) {
	center := &fakeNotificationCenter{}
	service := &PreviewService{notifier: center}
	if err := service.SendSystemNotification(context.Background(), "  ", "正文"); err == nil {
		t.Fatal("empty title should be rejected before calling the native center")
	}
	if len(center.categories) != 0 || len(center.sent) != 0 {
		t.Fatalf("invalid title reached native center: categories=%+v sent=%+v", center.categories, center.sent)
	}
}

func TestSendSystemNotificationUsesNativeCategoryAndReviewAction(t *testing.T) {
	center := &fakeNotificationCenter{}
	service := &PreviewService{notifier: center}
	if err := service.SendSystemNotification(context.Background(), "  回顾提醒  ", "  "); err != nil {
		t.Fatal(err)
	}
	if len(center.categories) != 1 || center.categories[0].ID != reviewNotificationCategoryID {
		t.Fatalf("categories = %+v", center.categories)
	}
	if len(center.categories[0].Actions) != 1 || center.categories[0].Actions[0].ID != reviewNotificationActionID {
		t.Fatalf("category actions = %+v", center.categories[0].Actions)
	}
	if len(center.sent) != 1 {
		t.Fatalf("sent %d notifications", len(center.sent))
	}
	got := center.sent[0]
	if got.ID != reviewNotificationID || got.Title != "回顾提醒" || got.Body != "该回顾一下了" {
		t.Fatalf("notification = %+v", got)
	}
	if got.CategoryID != reviewNotificationCategoryID || got.ThreadID != reviewNotificationThreadID {
		t.Fatalf("notification grouping = %+v", got)
	}
	if got.Data["action"] != notificationReviewAction {
		t.Fatalf("notification data = %+v", got.Data)
	}
}

func TestSendSystemNotificationReturnsNativeFailure(t *testing.T) {
	want := errors.New("native send failed")
	center := &fakeNotificationCenter{sendErr: want}
	service := &PreviewService{notifier: center}
	if err := service.SendSystemNotification(context.Background(), "标题", "正文"); !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestSystemNotificationPermissionDelegatesToNativeCenter(t *testing.T) {
	center := &fakeNotificationCenter{checkResult: false, requestResult: true}
	service := &PreviewService{notifier: center}
	checked, err := service.CheckSystemNotificationPermission(context.Background())
	if err != nil || checked {
		t.Fatalf("checked = %v, err = %v", checked, err)
	}
	requested, err := service.RequestSystemNotificationPermission(context.Background())
	if err != nil || !requested {
		t.Fatalf("requested = %v, err = %v", requested, err)
	}
}

func TestShouldOpenReviewNotification(t *testing.T) {
	tests := []struct {
		name     string
		response notifications.NotificationResponse
		want     bool
	}{
		{"default click", notifications.NotificationResponse{ID: reviewNotificationID, ActionIdentifier: notifications.DefaultActionIdentifier}, true},
		{"review action", notifications.NotificationResponse{ID: reviewNotificationID, ActionIdentifier: reviewNotificationActionID}, true},
		{"other notification", notifications.NotificationResponse{ID: "other", ActionIdentifier: notifications.DefaultActionIdentifier}, false},
		{"dismissal", notifications.NotificationResponse{ID: reviewNotificationID, ActionIdentifier: "com.apple.UNNotificationDismissActionIdentifier"}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := shouldOpenReviewNotification(test.response); got != test.want {
				t.Fatalf("shouldOpenReviewNotification() = %v, want %v", got, test.want)
			}
		})
	}
}

type fakeNotificationLifecycle struct{ startupErr error }

func (f fakeNotificationLifecycle) ServiceName() string { return "fake" }
func (f fakeNotificationLifecycle) ServiceStartup(context.Context, application.ServiceOptions) error {
	return f.startupErr
}
func (f fakeNotificationLifecycle) ServiceShutdown() error { return nil }

func TestOptionalNotificationServiceDoesNotBlockAppStartup(t *testing.T) {
	service := &optionalNotificationService{service: fakeNotificationLifecycle{startupErr: errors.New("no bundle identifier")}}
	if err := service.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		t.Fatalf("notification startup failure must not prevent the app from starting: %v", err)
	}
}
