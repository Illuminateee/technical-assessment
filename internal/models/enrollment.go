package models

import "time"

type EnrollmentStatus string

const (
	EnrollmentPending EnrollmentStatus = "pending"
	EnrollmentActive  EnrollmentStatus = "active"
	EnrollmentFailed  EnrollmentStatus = "failed"
)

type Enrollment struct {
	ID        uint             `gorm:"primaryKey;autoIncrement" json:"id"`
	StudentID uint             `gorm:"not null;index"           json:"student_id"`
	ProgramID string           `gorm:"not null;size:100"        json:"program_id"`
	Status    EnrollmentStatus `gorm:"not null;default:pending" json:"status"`
	CreatedAt time.Time        `gorm:"autoCreateTime"           json:"created_at"`
	UpdatedAt time.Time        `gorm:"autoUpdateTime"           json:"updated_at"`

	Student Student `gorm:"foreignKey:StudentID" json:"student,omitempty"`
}
