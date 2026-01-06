# Flash Sale Coupon System API

A high-performance REST API built in Golang for managing flash sale coupons with strict concurrency control and data consistency guarantees.

## Prerequisites

- **Docker Desktop** (or Docker Engine + Docker Compose)
  - Docker version 20.10 or higher
  - Docker Compose version 2.0 or higher

## How to Run

1. **Clone or navigate to the project directory:**
   ```bash
   cd /path/to/flash-sale-api
   ```

2. **Start the application using Docker Compose:**
   ```bash
   docker-compose up --build
   ```

   This command will:
   - Build the Go application Docker image
   - Start a PostgreSQL database container
   - Start the API server container
   - Wait for the database to be ready before starting the API

3. **Verify the application is running:**
   ```bash
   curl http://localhost:8080/health
   ```

   Expected response: `{"status":"ok"}`

4. **To stop the application:**
   ```bash
   docker-compose down
   ```

   To also remove volumes (database data):
   ```bash
   docker-compose down -v
   ```

## How to Test

### Manual Testing with cURL

#### 1. Create a Coupon
```bash
curl -X POST http://localhost:8080/api/coupons \
  -H "Content-Type: application/json" \
  -d '{"name": "PROMO_SUPER", "amount": 100}'
```

Expected response: `201 Created` with `{"message":"Coupon created successfully"}`

#### 2. Claim a Coupon
```bash
curl -X POST http://localhost:8080/api/coupons/claim \
  -H "Content-Type: application/json" \
  -d '{"user_id": "user_12345", "coupon_name": "PROMO_SUPER"}'
```

Expected response: `200 OK` with `{"message":"Coupon claimed successfully"}`

#### 3. Get Coupon Details
```bash
curl http://localhost:8080/api/coupons/PROMO_SUPER
```

Expected response:
```json
{
  "name": "PROMO_SUPER",
  "amount": 100,
  "remaining_amount": 99,
  "claimed_by": ["user_12345"]
}
```

### Stress Testing

The repository includes two test scripts for the required stress test scenarios:

#### Flash Sale Attack Test
Tests 50 concurrent requests for a coupon with only 5 items in stock.

```bash
chmod +x test_flash_sale.sh
./test_flash_sale.sh
```

**Expected Result:** Exactly 5 successful claims, 0 remaining stock, 45 failures (409 Conflict or 400 Bad Request).

#### Double Dip Attack Test
Tests 10 concurrent requests from the same user for the same coupon.

```bash
chmod +x test_double_dip.sh
./test_double_dip.sh
```

**Expected Result:** Exactly 1 successful claim, 9 failures (409 Conflict).

### Using a Load Testing Tool

For more detailed analysis, you can use tools like `ab` (Apache Bench) or `wrk`:

```bash
# Install wrk (macOS)
brew install wrk

# Flash Sale Test: 50 concurrent requests
echo '{"user_id":"user_1","coupon_name":"FLASH_SALE_TEST"}' > /tmp/claim.json
wrk -t4 -c50 -d10s -s claim.lua http://localhost:8080/api/coupons/claim
```

## API Endpoints

### POST /api/coupons
Creates a new coupon.

**Request Body:**
```json
{
  "name": "PROMO_SUPER",
  "amount": 100
}
```

**Response:** `201 Created`

### POST /api/coupons/claim
Claims a coupon for a user.

**Request Body:**
```json
{
  "user_id": "user_12345",
  "coupon_name": "PROMO_SUPER"
}
```

**Response Codes:**
- `200 OK` - Successfully claimed
- `409 Conflict` - User has already claimed this coupon
- `400 Bad Request` - Out of stock or invalid request
- `404 Not Found` - Coupon does not exist

### GET /api/coupons/{name}
Retrieves coupon details including remaining stock and list of users who claimed it.

**Response:**
```json
{
  "name": "PROMO_SUPER",
  "amount": 100,
  "remaining_amount": 0,
  "claimed_by": ["user_12345", "user_67890"]
}
```

## Architecture Notes

### Database Design

The system uses **two separate tables** to maintain separation of concerns:

1. **`coupons` Table:**
   - Stores coupon metadata: `name` (primary key), `amount` (remaining stock), `created_at`
   - The `amount` field is decremented atomically when a coupon is claimed

2. **`claims` Table:**
   - Stores claim history: `id`, `user_id`, `coupon_name`, `claimed_at`
   - Foreign key relationship to `coupons` table
   - **Critical:** Unique constraint on `(user_id, coupon_name)` pair

### Concurrency Control & Locking Strategy

The system ensures strict data consistency under high concurrency through:

1. **Database Transactions:**
   - The `ClaimCoupon` operation runs entirely within a single database transaction
   - All-or-nothing semantics: either all steps succeed or the transaction is rolled back

2. **Row-Level Locking:**
   - Uses `SELECT FOR UPDATE` on the coupon row to acquire an exclusive lock
   - This prevents concurrent transactions from reading stale stock values
   - The lock is held until the transaction commits or rolls back

3. **Unique Constraint Enforcement:**
   - The database-level unique constraint on `(user_id, coupon_name)` provides a final safety layer
   - Even if two transactions pass the initial duplicate check, only one can successfully insert the claim record
   - The second transaction will receive a unique constraint violation error

4. **Transaction Flow:**
   ```
   1. BEGIN TRANSACTION
   2. SELECT amount FROM coupons WHERE name = $1 FOR UPDATE  (locks row)
   3. SELECT id FROM claims WHERE user_id = $1 AND coupon_name = $2  (check duplicate)
   4. IF already claimed: ROLLBACK, return error
   5. IF amount <= 0: ROLLBACK, return error
   6. INSERT INTO claims (user_id, coupon_name) VALUES ($1, $2)
   7. UPDATE coupons SET amount = amount - 1 WHERE name = $1
   8. COMMIT TRANSACTION
   ```

### Why This Approach Works

- **Atomicity:** The entire claim process is atomic - no partial states
- **Isolation:** `SELECT FOR UPDATE` ensures serializable isolation for stock checks
- **Consistency:** Database constraints enforce business rules at the data layer
- **Durability:** PostgreSQL ACID guarantees ensure committed transactions persist

### Connection Pooling

The application uses connection pooling with the following settings:
- Max open connections: 100
- Max idle connections: 10
- Connection max lifetime: 1 hour

This allows the system to handle high concurrency while efficiently managing database connections.

## Environment Variables

The application can be configured using the following environment variables:

- `DB_HOST` - Database host (default: `localhost`)
- `DB_PORT` - Database port (default: `5432`)
- `DB_USER` - Database user (default: `postgres`)
- `DB_PASSWORD` - Database password (default: `postgres`)
- `DB_NAME` - Database name (default: `flashsale`)
- `PORT` - API server port (default: `8080`)

These are automatically set in `docker-compose.yml` but can be overridden for custom deployments.

