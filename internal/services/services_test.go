package services_test

import (
	"sync"
	"testing"

	"github.com/Illuminateee/technical-assessment/internal/database"
	"github.com/Illuminateee/technical-assessment/internal/models"
	"github.com/Illuminateee/technical-assessment/internal/services"
	"gorm.io/gorm"
)

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := database.New(":memory:")
	if err != nil {
		t.Fatalf("setup test db: %v", err)
	}
	return db
}

func seedStudent(t *testing.T, db *gorm.DB) *models.Student {
	t.Helper()
	svc := services.NewStudentService(db)
	s, err := svc.CreateStudent(services.CreateStudentInput{
		Name:       "Alice",
		SchoolName: "SMP Nusantara",
		Level:      8,
	})
	if err != nil {
		t.Fatalf("seed student: %v", err)
	}
	return s
}

func TestCreateStudent_Success(t *testing.T) {
	db := newTestDB(t)
	svc := services.NewStudentService(db)

	student, err := svc.CreateStudent(services.CreateStudentInput{
		Name:       "Budi",
		SchoolName: "SMA Harapan",
		Level:      10,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if student.ID == 0 {
		t.Error("expected non-zero student ID")
	}
	if student.Name != "Budi" {
		t.Errorf("expected name %q, got %q", "Budi", student.Name)
	}
}

func TestCreateEnrollment_StudentNotFound(t *testing.T) {
	db := newTestDB(t)
	studentSvc := services.NewStudentService(db)
	enrollSvc := services.NewEnrollmentService(db, studentSvc)

	_, err := enrollSvc.CreateEnrollment(services.CreateEnrollmentInput{
		StudentID: 99999,
		ProgramID: "prog-1",
	})

	if err == nil {
		t.Fatal("expected error for missing student, got nil")
	}
}

func TestCreateEnrollment_AtomicCreation(t *testing.T) {
	db := newTestDB(t)
	student := seedStudent(t, db)
	studentSvc := services.NewStudentService(db)
	enrollSvc := services.NewEnrollmentService(db, studentSvc)

	result, err := enrollSvc.CreateEnrollment(services.CreateEnrollmentInput{
		StudentID: student.ID,
		ProgramID: "prog-math",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.EnrollmentID == 0 {
		t.Error("expected non-zero enrollment ID")
	}
	if result.PaymentReference == "" {
		t.Error("expected non-empty payment reference")
	}

	var enrollment models.Enrollment
	db.First(&enrollment, result.EnrollmentID)
	if enrollment.Status != models.EnrollmentPending {
		t.Errorf("expected enrollment status %q, got %q", models.EnrollmentPending, enrollment.Status)
	}

	var payment models.Payment
	db.Where("payment_reference = ?", result.PaymentReference).First(&payment)
	if payment.Status != models.PaymentUnpaid {
		t.Errorf("expected payment status %q, got %q", models.PaymentUnpaid, payment.Status)
	}
}

func TestPaymentCallback_PaidUpdatesEnrollment(t *testing.T) {
	db := newTestDB(t)
	student := seedStudent(t, db)
	studentSvc := services.NewStudentService(db)
	enrollSvc := services.NewEnrollmentService(db, studentSvc)
	paymentSvc := services.NewPaymentService(db)

	enroll, _ := enrollSvc.CreateEnrollment(services.CreateEnrollmentInput{
		StudentID: student.ID,
		ProgramID: "prog-sci",
	})

	result, err := paymentSvc.ProcessCallback(services.CallbackInput{
		PaymentReference: enroll.PaymentReference,
		Status:           models.PaymentPaid,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.PaymentStatus != models.PaymentPaid {
		t.Errorf("expected payment status %q, got %q", models.PaymentPaid, result.PaymentStatus)
	}
	if result.EnrollmentStatus != models.EnrollmentActive {
		t.Errorf("expected enrollment status %q, got %q", models.EnrollmentActive, result.EnrollmentStatus)
	}
}

func TestPaymentCallback_FailedUpdatesEnrollment(t *testing.T) {
	db := newTestDB(t)
	student := seedStudent(t, db)
	studentSvc := services.NewStudentService(db)
	enrollSvc := services.NewEnrollmentService(db, studentSvc)
	paymentSvc := services.NewPaymentService(db)

	enroll, _ := enrollSvc.CreateEnrollment(services.CreateEnrollmentInput{
		StudentID: student.ID,
		ProgramID: "prog-art",
	})

	result, err := paymentSvc.ProcessCallback(services.CallbackInput{
		PaymentReference: enroll.PaymentReference,
		Status:           models.PaymentFailed,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.PaymentStatus != models.PaymentFailed {
		t.Errorf("expected payment status %q, got %q", models.PaymentFailed, result.PaymentStatus)
	}
	if result.EnrollmentStatus != models.EnrollmentFailed {
		t.Errorf("expected enrollment status %q, got %q", models.EnrollmentFailed, result.EnrollmentStatus)
	}
}

func TestPaymentCallback_Idempotent_Sequential(t *testing.T) {
	db := newTestDB(t)
	student := seedStudent(t, db)
	studentSvc := services.NewStudentService(db)
	enrollSvc := services.NewEnrollmentService(db, studentSvc)
	paymentSvc := services.NewPaymentService(db)

	enroll, _ := enrollSvc.CreateEnrollment(services.CreateEnrollmentInput{
		StudentID: student.ID,
		ProgramID: "prog-eng",
	})
	input := services.CallbackInput{
		PaymentReference: enroll.PaymentReference,
		Status:           models.PaymentPaid,
	}

	r1, err := paymentSvc.ProcessCallback(input)
	if err != nil {
		t.Fatalf("first callback error: %v", err)
	}
	if r1.AlreadyProcessed {
		t.Error("first call should NOT be marked as already processed")
	}

	r2, err := paymentSvc.ProcessCallback(input)
	if err != nil {
		t.Fatalf("second callback error: %v", err)
	}
	if !r2.AlreadyProcessed {
		t.Error("second call SHOULD be marked as already processed")
	}

	var payment models.Payment
	db.Where("payment_reference = ?", enroll.PaymentReference).First(&payment)
	if payment.Status != models.PaymentPaid {
		t.Errorf("expected payment to remain %q, got %q", models.PaymentPaid, payment.Status)
	}
}

func TestPaymentCallback_Idempotent_Concurrent(t *testing.T) {
	const goroutines = 20

	db := newTestDB(t)
	student := seedStudent(t, db)
	studentSvc := services.NewStudentService(db)
	enrollSvc := services.NewEnrollmentService(db, studentSvc)
	paymentSvc := services.NewPaymentService(db)

	enroll, _ := enrollSvc.CreateEnrollment(services.CreateEnrollmentInput{
		StudentID: student.ID,
		ProgramID: "prog-concurrent",
	})
	input := services.CallbackInput{
		PaymentReference: enroll.PaymentReference,
		Status:           models.PaymentPaid,
	}

	var (
		wg             sync.WaitGroup
		processedCount int
		mu             sync.Mutex
		errors         []error
	)

	gate := make(chan struct{})

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			result, err := paymentSvc.ProcessCallback(input)
			if err != nil {
				mu.Lock()
				errors = append(errors, err)
				mu.Unlock()
				return
			}
			if !result.AlreadyProcessed {
				mu.Lock()
				processedCount++
				mu.Unlock()
			}
		}()
	}

	close(gate)
	wg.Wait()

	if len(errors) > 0 {
		t.Errorf("got %d errors in concurrent test: first=%v", len(errors), errors[0])
	}

	if processedCount != 1 {
		t.Errorf("expected exactly 1 goroutine to process payment, got %d", processedCount)
	}

	var payment models.Payment
	db.Where("payment_reference = ?", enroll.PaymentReference).First(&payment)
	if payment.Status != models.PaymentPaid {
		t.Errorf("expected final payment status %q, got %q", models.PaymentPaid, payment.Status)
	}
}
