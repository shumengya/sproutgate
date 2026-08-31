package storage

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"sproutgate-backend/internal/auth"
	"sproutgate-backend/internal/models"
)

const (
	QRLoginStatusPending = "pending"
	QRLoginStatusRevoked = "revoked"
	// QRLoginStatusConsumed 保留兼容历史数据；有效期内可重复扫码，不再写入 consumed
	QRLoginStatusConsumed = "consumed"
	DefaultQRLoginTTL     = 5 * time.Minute
)

// QRLoginTicket 领域模型。
type QRLoginTicket struct {
	Ticket     string
	Account    string
	Status     string
	ExpiresAt  time.Time
	CreatedAt  string
	ConsumedAt string // 历史字段：最后一次成功扫码时间（可选）
}

func (t QRLoginTicket) IsExpired() bool {
	return time.Now().After(t.ExpiresAt)
}

func (t QRLoginTicket) EffectiveStatus() string {
	if t.Status == QRLoginStatusRevoked {
		return QRLoginStatusRevoked
	}
	if t.IsExpired() {
		return "expired"
	}
	// 历史 once-only 票若已 consumed 但仍在有效期内，也允许继续扫（按用户多设备需求）
	if t.Status == QRLoginStatusPending || t.Status == QRLoginStatusConsumed {
		return QRLoginStatusPending
	}
	return t.Status
}

// CreateQRLoginTicket 已登录用户创建扫码票（有效期内可被多台设备扫码登录）。
func (s *Store) CreateQRLoginTicket(account string, ttl time.Duration) (QRLoginTicket, error) {
	account = strings.TrimSpace(account)
	if account == "" {
		return QRLoginTicket{}, errors.New("account required")
	}
	if ttl <= 0 {
		ttl = DefaultQRLoginTTL
	}
	raw, err := auth.RandomURLToken(24)
	if err != nil {
		return QRLoginTicket{}, err
	}
	now := time.Now()
	exp := now.Add(ttl)
	row := DBQRLoginTicket{
		Ticket:    raw,
		Account:   account,
		Status:    QRLoginStatusPending,
		ExpiresAt: exp.UTC().Format(time.RFC3339),
		CreatedAt: models.NowISO(),
	}
	if err := s.db.Create(&row).Error; err != nil {
		return QRLoginTicket{}, err
	}
	return QRLoginTicket{
		Ticket:    row.Ticket,
		Account:   row.Account,
		Status:    row.Status,
		ExpiresAt: exp,
		CreatedAt: row.CreatedAt,
	}, nil
}

func (s *Store) GetQRLoginTicket(ticket string) (QRLoginTicket, bool, error) {
	ticket = strings.TrimSpace(ticket)
	if ticket == "" {
		return QRLoginTicket{}, false, nil
	}
	var row DBQRLoginTicket
	err := s.db.First(&row, "ticket = ?", ticket).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return QRLoginTicket{}, false, nil
	}
	if err != nil {
		return QRLoginTicket{}, false, err
	}
	exp, _ := time.Parse(time.RFC3339, row.ExpiresAt)
	return QRLoginTicket{
		Ticket:     row.Ticket,
		Account:    row.Account,
		Status:     row.Status,
		ExpiresAt:  exp,
		CreatedAt:  row.CreatedAt,
		ConsumedAt: row.ConsumedAt,
	}, true, nil
}

// ClaimQRLoginTicket 校验票可用并返回账户（有效期内可重复调用，不一次性作废）。
func (s *Store) ClaimQRLoginTicket(ticket string) (account string, err error) {
	t, found, err := s.GetQRLoginTicket(ticket)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("ticket not found")
	}
	if t.Status == QRLoginStatusRevoked {
		return "", errors.New("ticket revoked")
	}
	if t.IsExpired() {
		_ = s.db.Model(&DBQRLoginTicket{}).Where("ticket = ? AND status = ?", t.Ticket, QRLoginStatusPending).
			Update("status", QRLoginStatusRevoked)
		return "", errors.New("ticket expired")
	}
	if strings.TrimSpace(t.Account) == "" {
		return "", errors.New("ticket not bound")
	}
	// 记录最近一次成功扫码时间（不改变 status，保持可复用）
	now := models.NowISO()
	_ = s.db.Model(&DBQRLoginTicket{}).Where("ticket = ?", t.Ticket).Update("consumed_at", now)
	return t.Account, nil
}

// ConsumeQRLoginTicket 兼容旧名，转发到可复用 claim。
func (s *Store) ConsumeQRLoginTicket(ticket string) (account string, err error) {
	return s.ClaimQRLoginTicket(ticket)
}

// RevokeQRLoginTicket 创建者主动作废（之后任何设备均不可再扫）。
func (s *Store) RevokeQRLoginTicket(ticket, account string) error {
	t, found, err := s.GetQRLoginTicket(ticket)
	if err != nil {
		return err
	}
	if !found || t.Account != account {
		return errors.New("ticket not found")
	}
	if t.Status == QRLoginStatusRevoked {
		return nil
	}
	return s.db.Model(&DBQRLoginTicket{}).Where("ticket = ?", ticket).Update("status", QRLoginStatusRevoked).Error
}
