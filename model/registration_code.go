package model

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	RegistrationCodeStatusEnabled  = 1
	RegistrationCodeStatusDisabled = 2

	registrationCodeLength  = 16
	registrationCodeCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	ErrRegistrationCodeRequired = errors.New("registration code is required")
	ErrRegistrationCodeInvalid  = errors.New("registration code is invalid or expired")
)

type RegistrationCode struct {
	Id        int    `json:"id" gorm:"primaryKey"`
	Code      string `json:"code" gorm:"type:varchar(64);not null;uniqueIndex"`
	Status    int    `json:"status" gorm:"not null;default:1;index"`
	MaxUses   int    `json:"max_uses" gorm:"not null;default:1"`
	UsedCount int    `json:"used_count" gorm:"not null;default:0"`
	ExpiresAt int64  `json:"expires_at" gorm:"type:bigint;not null;default:0"`
	CreatedBy int    `json:"created_by" gorm:"not null;default:0"`
	CreatedAt int64  `json:"created_at" gorm:"type:bigint;not null;default:0;autoCreateTime"`
}

func (RegistrationCode) TableName() string {
	return "registration_codes"
}

type RegistrationCodeUsage struct {
	Id       int    `json:"id" gorm:"primaryKey"`
	CodeId   int    `json:"code_id" gorm:"not null;index"`
	Code     string `json:"code" gorm:"type:varchar(64);not null"`
	UserId   int    `json:"user_id" gorm:"not null;index"`
	Username string `json:"username" gorm:"type:varchar(64);not null"`
	UsedAt   int64  `json:"used_at" gorm:"type:bigint;not null;default:0"`
}

func (RegistrationCodeUsage) TableName() string {
	return "registration_code_usages"
}

func NormalizeRegistrationCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func generateRegistrationCode() (string, error) {
	code := make([]byte, registrationCodeLength)
	limit := big.NewInt(int64(len(registrationCodeCharset)))
	for i := range code {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		code[i] = registrationCodeCharset[n.Int64()]
	}
	return string(code), nil
}

// ValidateRegistrationCode checks whether a code can currently be used without
// consuming it. Registration handlers call it before user-existence checks so a
// missing or unusable code cannot be used to probe registered usernames.
func ValidateRegistrationCode(code string) error {
	normalized := NormalizeRegistrationCode(code)
	if normalized == "" {
		return ErrRegistrationCodeRequired
	}
	var found RegistrationCode
	now := common.GetTimestamp()
	err := DB.Where("code = ? AND status = ? AND used_count < max_uses AND (expires_at = 0 OR expires_at > ?)",
		normalized, RegistrationCodeStatusEnabled, now).Limit(1).Find(&found).Error
	if err != nil {
		return err
	}
	if found.Id == 0 {
		return ErrRegistrationCodeInvalid
	}
	return nil
}

// ReserveRegistrationCodeTx atomically claims one use of a code inside the
// caller's transaction. The conditional UPDATE keeps concurrent registrations
// from exceeding max_uses and works on SQLite, MySQL, and PostgreSQL.
func ReserveRegistrationCodeTx(tx *gorm.DB, code string) (*RegistrationCode, error) {
	normalized := NormalizeRegistrationCode(code)
	if normalized == "" {
		return nil, ErrRegistrationCodeRequired
	}
	now := common.GetTimestamp()
	result := tx.Model(&RegistrationCode{}).
		Where("code = ? AND status = ? AND used_count < max_uses AND (expires_at = 0 OR expires_at > ?)",
			normalized, RegistrationCodeStatusEnabled, now).
		UpdateColumn("used_count", gorm.Expr("used_count + 1"))
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrRegistrationCodeInvalid
	}
	var reserved RegistrationCode
	if err := tx.Where("code = ?", normalized).First(&reserved).Error; err != nil {
		return nil, err
	}
	return &reserved, nil
}

func RecordRegistrationCodeUsageTx(tx *gorm.DB, code *RegistrationCode, user *User) error {
	return tx.Create(&RegistrationCodeUsage{
		CodeId:   code.Id,
		Code:     code.Code,
		UserId:   user.Id,
		Username: user.Username,
		UsedAt:   common.GetTimestamp(),
	}).Error
}

func GenerateRegistrationCodes(count int, maxUses int, expiresAt int64, createdBy int) ([]RegistrationCode, error) {
	created := make([]RegistrationCode, 0, count)
	err := DB.Transaction(func(tx *gorm.DB) error {
		for range count {
			inserted := false
			for range 10 {
				code, err := generateRegistrationCode()
				if err != nil {
					return err
				}
				var exists int64
				if err := tx.Model(&RegistrationCode{}).Where("code = ?", code).Count(&exists).Error; err != nil {
					return err
				}
				if exists > 0 {
					continue
				}
				record := RegistrationCode{
					Code:      code,
					Status:    RegistrationCodeStatusEnabled,
					MaxUses:   maxUses,
					ExpiresAt: expiresAt,
					CreatedBy: createdBy,
					CreatedAt: common.GetTimestamp(),
				}
				if err := tx.Create(&record).Error; err != nil {
					return err
				}
				created = append(created, record)
				inserted = true
				break
			}
			if !inserted {
				return errors.New("failed to generate unique registration code")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

type RegistrationCodeQuery struct {
	Keyword string
	Status  int
}

func GetRegistrationCodes(pageInfo *common.PageInfo, query RegistrationCodeQuery) ([]RegistrationCode, int64, error) {
	keyword := NormalizeRegistrationCode(query.Keyword)
	filter := func() *gorm.DB {
		tx := DB.Model(&RegistrationCode{})
		if keyword != "" {
			tx = tx.Where("code LIKE ?", "%"+keyword+"%")
		}
		if query.Status == RegistrationCodeStatusEnabled || query.Status == RegistrationCodeStatusDisabled {
			tx = tx.Where("status = ?", query.Status)
		}
		return tx
	}
	var total int64
	if err := filter().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var codes []RegistrationCode
	err := filter().Order("id DESC").Offset(pageInfo.GetStartIdx()).Limit(pageInfo.GetPageSize()).Find(&codes).Error
	if err != nil {
		return nil, 0, err
	}
	return codes, total, nil
}

func UpdateRegistrationCodeStatus(id int, status int) error {
	result := DB.Model(&RegistrationCode{}).Where("id = ?", id).Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func DeleteRegistrationCode(id int) error {
	result := DB.Where("id = ?", id).Delete(&RegistrationCode{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
