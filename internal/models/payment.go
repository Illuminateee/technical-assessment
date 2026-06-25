package models

import "time"

type PaymentStatus string

const (
	PaymentUnpaid PaymentStatus = "unpaid"
	PaymentPaid   PaymentStatus = "paid"
	PaymentFailed PaymentStatus = "failed"
)

type Payment struct {
	ID               uint          `gorm:"primaryKey;autoIncrement"      json:"id"`
	EnrollmentID     uint          `gorm:"not null;index"                json:"enrollment_id"`
	PaymentReference string        `gorm:"not null;uniqueIndex;size:100" json:"payment_reference"`
	Status           PaymentStatus `gorm:"not null;default:unpaid"       json:"status"`
	ProcessedAt      *time.Time    `gorm:"default:null"                  json:"processed_at"`
	CreatedAt        time.Time     `gorm:"autoCreateTime"                json:"created_at"`
	UpdatedAt        time.Time     `gorm:"autoUpdateTime"                json:"updated_at"`

	Enrollment Enrollment `gorm:"foreignKey:EnrollmentID" json:"enrollment,omitempty"`
}
