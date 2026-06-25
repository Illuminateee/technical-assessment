package services

import (
	"fmt"

	"github.com/Illuminateee/technical-assessment/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type EnrollmentService struct {
	db             *gorm.DB
	studentService *StudentService
}

func NewEnrollmentService(db *gorm.DB, ss *StudentService) *EnrollmentService {
	return &EnrollmentService{db: db, studentService: ss}
}

type CreateEnrollmentInput struct {
	StudentID uint   `json:"student_id" binding:"required,min=1"`
	ProgramID string `json:"program_id" binding:"required,min=1,max=100"`
}

type EnrollmentResult struct {
	EnrollmentID     uint   `json:"enrollment_id"`
	PaymentReference string `json:"payment_reference"`
}

func (s *EnrollmentService) CreateEnrollment(input CreateEnrollmentInput) (*EnrollmentResult, error) {
	student, err := s.studentService.GetStudentByID(input.StudentID)
	if err != nil {
		return nil, fmt.Errorf("lookup student: %w", err)
	}
	if student == nil {
		return nil, ErrStudentNotFound
	}

	paymentRef := uuid.New().String()

	var result EnrollmentResult

	txErr := s.db.Transaction(func(tx *gorm.DB) error {
		enrollment := &models.Enrollment{
			StudentID: input.StudentID,
			ProgramID: input.ProgramID,
			Status:    models.EnrollmentPending,
		}
		if err := tx.Create(enrollment).Error; err != nil {
			return fmt.Errorf("create enrollment: %w", err)
		}

		payment := &models.Payment{
			EnrollmentID:     enrollment.ID,
			PaymentReference: paymentRef,
			Status:           models.PaymentUnpaid,
		}
		if err := tx.Create(payment).Error; err != nil {
			return fmt.Errorf("create payment: %w", err)
		}

		result = EnrollmentResult{
			EnrollmentID:     enrollment.ID,
			PaymentReference: payment.PaymentReference,
		}
		return nil
	})

	if txErr != nil {
		return nil, txErr
	}

	return &result, nil
}

var ErrStudentNotFound = fmt.Errorf("student not found")
