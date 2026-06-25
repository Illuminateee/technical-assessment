package services

import (
	"errors"
	"fmt"

	"github.com/Illuminateee/technical-assessment/internal/models"
	"gorm.io/gorm"
)

type StudentService struct {
	db *gorm.DB
}

func NewStudentService(db *gorm.DB) *StudentService {
	return &StudentService{db: db}
}

type CreateStudentInput struct {
	Name       string `json:"name"        binding:"required,min=2,max=255"`
	SchoolName string `json:"school_name" binding:"required,min=2,max=255"`
	Level      int    `json:"level"       binding:"required,min=7,max=12"`
}

func (s *StudentService) CreateStudent(input CreateStudentInput) (*models.Student, error) {
	student := &models.Student{
		Name:       input.Name,
		SchoolName: input.SchoolName,
		Level:      input.Level,
	}

	if err := s.db.Create(student).Error; err != nil {
		return nil, fmt.Errorf("create student: %w", err)
	}

	return student, nil
}

func (s *StudentService) GetStudentByID(id uint) (*models.Student, error) {
	var student models.Student
	err := s.db.First(&student, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get student: %w", err)
	}
	return &student, nil
}
