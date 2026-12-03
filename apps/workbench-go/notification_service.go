package main

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"knowflick.local/workbench-go/internal/errtext"
)

const (
	reviewNotificationID         = "knowflick-review-reminder"
	reviewNotificationCategoryID = "knowflick.review-reminder"
	reviewNotificationActionID   = "knowflick.open-review"
	reviewNotificationThreadID   = "review-reminders"
	notificationEvent            = "knowflick:notification-action"
	notificationReviewAction     = "review"
)

// systemNotificationCenter 是原生通知中心的最小接缝：测试可替换，生产由 Wails 提供。
type systemNotificationCenter interface {
	CheckNotificationAuthorization() (bool, error)
	RequestNotificationAuthorization() (bool, error)
	RegisterNotificationCategory(notifications.NotificationCategory) error
	SendNotificationWithActions(notifications.NotificationOptions) error
}

// notificationLifecycle 只包装 Wails 服务的生命周期；不把原生通知方法额外暴露给前端。
type notificationLifecycle interface {
	ServiceName() string
	ServiceStartup(context.Context, application.ServiceOptions) error
	ServiceShutdown() error
}

// optionalNotificationService 让通知能力缺失时应用仍可启动。
// 开发二进制没有 .app 的 bundle identifier，Wails 的原生通知服务会拒绝启动；
// 这是「通知不可用」，不是「KnowFlick 不可用」，不能连带阻断主程序。
type optionalNotificationService struct {
	service notificationLifecycle
}

func (s *optionalNotificationService) ServiceName() string { return s.service.ServiceName() }

func (s *optionalNotificationService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if err := s.service.ServiceStartup(ctx, options); err != nil {
		log.Printf("原生通知中心不可用：%v", err)
	}
	return nil
}

func (s *optionalNotificationService) ServiceShutdown() error { return s.service.ServiceShutdown() }

func (s *PreviewService) notificationCenter() (systemNotificationCenter, error) {
	if s.notifier == nil {
		return nil, errors.New("原生通知中心尚未初始化")
	}
	return s.notifier, nil
}

// CheckSystemNotificationPermission 返回系统通知权限的真实状态。
func (s *PreviewService) CheckSystemNotificationPermission(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	center, err := s.notificationCenter()
	if err != nil {
		return false, err
	}
	return center.CheckNotificationAuthorization()
}

// RequestSystemNotificationPermission 在用户显式开启通知时请求系统权限。
func (s *PreviewService) RequestSystemNotificationPermission(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	center, err := s.notificationCenter()
	if err != nil {
		return false, err
	}
	return center.RequestNotificationAuthorization()
}

// SendSystemNotification 通过 macOS 原生通知中心提醒主动回顾。
// 固定 ID 让后续提醒替换同一条通知，分类提供「打开复盘」动作；默认点击同样跳转。
func (s *PreviewService) SendSystemNotification(ctx context.Context, title, body string) error {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" {
		return errors.New("通知标题不能为空")
	}
	if body == "" {
		body = "该回顾一下了"
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	center, err := s.notificationCenter()
	if err != nil {
		return err
	}
	category := notifications.NotificationCategory{
		ID: reviewNotificationCategoryID,
		Actions: []notifications.NotificationAction{
			{ID: reviewNotificationActionID, Title: "打开复盘"},
		},
	}
	if err := center.RegisterNotificationCategory(category); err != nil {
		return errtext.Wrap("登记通知分类失败", err)
	}
	if err := center.SendNotificationWithActions(notifications.NotificationOptions{
		ID:         reviewNotificationID,
		Title:      title,
		Body:       body,
		CategoryID: reviewNotificationCategoryID,
		ThreadID:   reviewNotificationThreadID,
		Data:       map[string]interface{}{"action": notificationReviewAction},
	}); err != nil {
		return errtext.Wrap("系统通知发送失败", err)
	}
	return nil
}

func shouldOpenReviewNotification(response notifications.NotificationResponse) bool {
	if response.ID != reviewNotificationID {
		return false
	}
	return response.ActionIdentifier == notifications.DefaultActionIdentifier ||
		response.ActionIdentifier == reviewNotificationActionID
}
