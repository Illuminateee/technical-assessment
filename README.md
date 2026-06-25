# Student Enrollment REST API

REST API sederhana untuk pendaftaran siswa di kelas dan pembayaran, dibangun dengan **Go + Gin + GORM + SQLite**.

## Fitur Utama

| Fitur | Detail |
|---|---|
| **POST /api/student** | Registrasi siswa baru dengan validasi input |
| **POST /api/enrollments** | Enroll siswa ke program (atomic: enrollment + payment satu transaksi) |
| **POST /api/payments/callback** | Webhook payment gateway — **idempoten & race-safe** |
| Race condition protection | In-process `sync.Mutex` (per payment reference) + DB `SELECT FOR UPDATE` |
| Idempotency | Callback ganda dari gateway tidak menghasilkan double-update |

---

## Tech Stack

- **Go 1.21+**
- **[Gin](https://github.com/gin-gonic/gin)** — HTTP framework
- **[GORM](https://gorm.io/)** — ORM
- **[SQLite](https://github.com/gorm-io/sqlite)** — Database (zero-setup, bisa ganti PostgreSQL)
- **[google/uuid](https://github.com/google/uuid)** — Payment reference generator

---

## Prasyarat

- Go 1.21 atau lebih baru → [unduh](https://go.dev/dl/)
- (Opsional) `curl` atau [Postman](https://postman.com) untuk testing

Verifikasi instalasi:

```bash
go version
# go version go1.21.x ...
```

---

## Menjalankan di Local

### 1. Clone & masuk ke direktori

```bash
git clone https://github.com/Illuminateee/technical-assessment.git
cd technical-assessment
```

### 2. Salin file konfigurasi

```bash
cp .env.example .env
```

### 3. Download dependensi

```bash
go mod tidy
```

### 4. Jalankan server

```bash
go run ./cmd/server
```

Output yang diharapkan:
```
database ready at ./data/enrollment.db
server listening on :8080
```

Server berjalan di `http://localhost:8080`.

---

## Endpoint API

### Health Check

```bash
curl http://localhost:8080/health
# {"status":"ok"}
```

---

### 1. POST /api/student — Registrasi Siswa

**Request**

```bash
curl -s -X POST http://localhost:8080/api/student \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Budi Santoso",
    "school_name": "SMP Nusantara",
    "level": 8
  }' | jq
```

**Response 201 Created**

```json
{
  "success": true,
  "data": {
    "id": 1,
    "name": "Budi Santoso",
    "school_name": "SMP Nusantara",
    "level": 8,
    "created_at": "2024-01-01T10:00:00Z",
    "updated_at": "2024-01-01T10:00:00Z"
  }
}
```

**Validasi**

| Field | Aturan |
|---|---|
| `name` | wajib, min 2 karakter, max 255 |
| `school_name` | wajib, min 2 karakter, max 255 |
| `level` | wajib, integer antara **7-12** |

**Contoh error validasi**

```bash
curl -s -X POST http://localhost:8080/api/student \
  -H "Content-Type: application/json" \
  -d '{"name":"A","school_name":"X","level":13}' | jq
# {"error":"validation_error","message":"Key: 'CreateStudentInput.Level' ..."}
```

---

### 2. POST /api/enrollments — Daftarkan Siswa ke Program

**Request**

```bash
curl -s -X POST http://localhost:8080/api/enrollments \
  -H "Content-Type: application/json" \
  -d '{
    "student_id": 1,
    "program_id": "prog-matematika-kelas-8"
  }' | jq
```

**Response 201 Created**

```json
{
  "success": true,
  "data": {
    "enrollment_id": 1,
    "payment_reference": "550e8400-e29b-41d4-a716-446655440000"
  }
}
```

Enrollment dibuat dengan status `pending`, payment dibuat dengan status `unpaid`.
Keduanya dibuat dalam **satu transaksi DB** — atomic.

---

### 3. POST /api/payments/callback — Webhook Payment Gateway

**Request — paid**

```bash
curl -s -X POST http://localhost:8080/api/payments/callback \
  -H "Content-Type: application/json" \
  -d '{
    "payment_reference": "550e8400-e29b-41d4-a716-446655440000",
    "status": "paid"
  }' | jq
```

**Response 200 OK**

```json
{
  "success": true,
  "data": {
    "payment_reference": "550e8400-e29b-41d4-a716-446655440000",
    "payment_status": "paid",
    "enrollment_status": "active",
    "already_processed": false
  }
}
```

**Idempotency — callback ke-2 (tidak ada perubahan)**

```json
{
  "success": true,
  "data": {
    "payment_reference": "...",
    "payment_status": "paid",
    "enrollment_status": "active",
    "already_processed": true
  }
}
```

---

## Menjalankan Tests

### Unit Tests + Race Detector

```bash
go test -race -v ./internal/services/...
```


### Test Spesifik

```bash
# Hanya test concurrent race condition
go test -race -v -run TestPaymentCallback_Idempotent_Concurrent ./internal/services/...
```

---

## Testing Race Condition Secara Manual (HTTP)

Jalankan server terlebih dahulu, lalu jalankan skrip berikut:

```bash
# 1. Buat student
STUDENT=$(curl -s -X POST http://localhost:8080/api/student \
  -H "Content-Type: application/json" \
  -d '{"name":"Test Siswa","school_name":"SMA Test","level":10}')
STUDENT_ID=$(echo $STUDENT | jq -r '.data.id')

# 2. Buat enrollment
ENROLL=$(curl -s -X POST http://localhost:8080/api/enrollments \
  -H "Content-Type: application/json" \
  -d "{\"student_id\": $STUDENT_ID, \"program_id\": \"prog-test\"}")
PAY_REF=$(echo $ENROLL | jq -r '.data.payment_reference')

echo "Payment Reference: $PAY_REF"

# 3. Kirim 10 callback bersamaan (simulasi race condition)
for i in $(seq 1 10); do
  curl -s -X POST http://localhost:8080/api/payments/callback \
    -H "Content-Type: application/json" \
    -d "{\"payment_reference\":\"$PAY_REF\",\"status\":\"paid\"}" &
done
wait

echo "Selesai. Verifikasi: hanya 1 response yang memiliki already_processed=false"
```

---

## Penjelasan Race Condition & Idempotency

### Skenario

Payment gateway terkadang mengirim callback yang sama lebih dari sekali (network retry, timeout, dsb.). API harus memproses tepat satu kali.

### Solusi: Two-Layer Defence

```
Goroutine A (paid) --+
                     +--> sync.Mutex (per ref) --> BEGIN TX --> SELECT FOR UPDATE --> status=unpaid -> UPDATE -> COMMIT
Goroutine B (paid) --+                             +-> (blocked) --> SELECT FOR UPDATE --> status=paid -> no-op -> RETURN
```

**Layer 1 — sync.Mutex per payment reference** (`internal/services/payment.go`)
- Mencegah 2 goroutine di server yang sama masuk bersamaan
- Mutex dikelola dalam map `keyedMu[paymentRef]`, sehingga callback untuk payment berbeda tidak saling menunggu

**Layer 2 — SELECT ... FOR UPDATE dalam transaksi DB**
- Mengunci row di level database
- Mencegah race di multi-instance/replica deployment
- Goroutine kedua yang unlock akan melihat `status != "unpaid"` dan langsung kembali tanpa update

### SQLite WAL Mode

SQLite diaktifkan dengan WAL (Write-Ahead Logging) mode:

```sql
PRAGMA journal_mode=WAL;
PRAGMA busy_timeout=5000;
```

---

## Struktur Proyek

```
technical-assessment/
├── cmd/
│   └── server/
│       └── main.go              # Entry point, dependency injection
├── internal/
│   ├── config/
│   │   └── config.go            # Konfigurasi dari env vars
│   ├── database/
│   │   └── database.go          # Init DB, WAL mode, auto-migrate
│   ├── models/
│   │   ├── student.go
│   │   ├── enrollment.go
│   │   └── payment.go
│   ├── services/
│   │   ├── student.go
│   │   ├── enrollment.go
│   │   ├── payment.go           # Race-safe + idempotent callback
│   │   └── services_test.go     # Test suite lengkap
│   └── handlers/
│       ├── student.go
│       ├── enrollment.go
│       ├── payment.go
│       └── response.go
├── .env.example
├── go.mod
└── README.md
```

---

## Konfigurasi Environment

| Variabel | Default | Keterangan |
|---|---|---|
| `PORT` | `8080` | Port server |
| `DB_PATH` | `./data/enrollment.db` | Path file SQLite |
| `APP_ENV` | `development` | Mode (development/production) |
