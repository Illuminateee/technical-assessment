package services

import (
	"fmt"
	"sync"
	"time"

	"github.com/Illuminateee/technical-assessment/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PaymentService struct {
	db *gorm.DB

	mu      sync.Mutex
	keyedMu map[string]*sync.Mutex
}

func NewPaymentService(db *gorm.DB) *PaymentService {
	return &PaymentService{
		db:      db,
		keyedMu: make(map[string]*sync.Mutex),
	}
}

type CallbackInput struct {
	PaymentReference string               `json:"payment_reference" binding:"required"`
	Status           models.PaymentStatus `json:"status"            binding:"required,oneof=paid failed"`
}

type CallbackResult struct {
	PaymentReference string                  `json:"payment_reference"`
	PaymentStatus    models.PaymentStatus    `json:"payment_status"`
	EnrollmentStatus models.EnrollmentStatus `json:"enrollment_status"`
	AlreadyProcessed bool                    `json:"already_processed"`
}

func (s *PaymentService) lockForRef(ref string) func() {
	s.mu.Lock()
	mu, ok := s.keyedMu[ref]
	if !ok {
		mu = &sync.Mutex{}
		s.keyedMu[ref] = mu
	}
	s.mu.Unlock()

	mu.Lock()
	return func() {
		mu.Unlock()
		s.mu.Lock()
		delete(s.keyedMu, ref)
		s.mu.Unlock()
	}
}

func (s *PaymentService) ProcessCallback(input CallbackInput) (*CallbackResult, error) {
	unlock := s.lockForRef(input.PaymentReference)
	defer unlock()

	var result CallbackResult

	txErr := s.db.Transaction(func(tx *gorm.DB) error {
		var payment models.Payment
		err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("payment_reference = ?", input.PaymentReference).
			First(&payment).Error

		if err != nil {
			return fmt.Errorf("find payment: %w", err)
		}

		if payment.Status != models.PaymentUnpaid {
			result = CallbackResult{
				PaymentReference: payment.PaymentReference,
				PaymentStatus:    payment.Status,
				AlreadyProcessed: true,
			}
			var enrollment models.Enrollment
			if err := tx.First(&enrollment, payment.EnrollmentID).Error; err == nil {
				result.EnrollmentStatus = enrollment.Status
			}
			return nil
		}

		now := time.Now()
		var newPaymentStatus models.PaymentStatus
		var newEnrollmentStatus models.EnrollmentStatus

		switch input.Status {
		case models.PaymentPaid:
			newPaymentStatus = models.PaymentPaid
			newEnrollmentStatus = models.EnrollmentActive
		case models.PaymentFailed:
			newPaymentStatus = models.PaymentFailed
			newEnrollmentStatus = models.EnrollmentFailed
		default:
			return fmt.Errorf("unrecognised payment status: %s", input.Status)
		}

		if err := tx.Model(&payment).Updates(map[string]any{
			"status":       newPaymentStatus,
			"processed_at": now,
		}).Error; err != nil {
			return fmt.Errorf("update payment: %w", err)
		}

		if err := tx.Model(&models.Enrollment{}).
			Where("id = ?", payment.EnrollmentID).
			Update("status", newEnrollmentStatus).Error; err != nil {
			return fmt.Errorf("update enrollment: %w", err)
		}

		result = CallbackResult{
			PaymentReference: payment.PaymentReference,
			PaymentStatus:    newPaymentStatus,
			EnrollmentStatus: newEnrollmentStatus,
			AlreadyProcessed: false,
		}
		return nil
	})

	if txErr != nil {
		return nil, txErr
	}

	return &result, nil
}

var ErrPaymentNotFound = fmt.Errorf("payment not found")
