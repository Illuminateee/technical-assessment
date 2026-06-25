package models

import (
	"time"
)

type Student struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name       string    `gorm:"not null;size:255"        json:"name"`
	SchoolName string    `gorm:"not null;size:255"        json:"school_name"`
	Level      int       `gorm:"not null"                 json:"level"`
	CreatedAt  time.Time `gorm:"autoCreateTime"           json:"created_at"`
	UpdatedAt  time.Time `gorm:"autoUpdateTime"           json:"updated_at"`
}
