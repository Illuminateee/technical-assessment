package main

import (
	"fmt"
	"log"

	"github.com/Illuminateee/technical-assessment/internal/config"
	"github.com/Illuminateee/technical-assessment/internal/database"
	"github.com/Illuminateee/technical-assessment/internal/handlers"
	"github.com/Illuminateee/technical-assessment/internal/services"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	db, err := database.New(cfg.DSN)
	if err != nil {
		log.Fatalf("failed to initialise database: %v", err)
	}
	log.Printf("database ready")
	studentSvc := services.NewStudentService(db)
	enrollmentSvc := services.NewEnrollmentService(db, studentSvc)
	paymentSvc := services.NewPaymentService(db)
	studentHandler := handlers.NewStudentHandler(studentSvc)
	enrollmentHandler := handlers.NewEnrollmentHandler(enrollmentSvc)
	paymentHandler := handlers.NewPaymentHandler(paymentSvc)
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	api := r.Group("/api")
	{
		api.POST("/student", studentHandler.Create)
		api.POST("/enrollments", enrollmentHandler.Create)
		api.POST("/payments/callback", paymentHandler.Callback)
	}

	addr := fmt.Sprintf(":%s", cfg.Port)
	log.Printf("server listening on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
