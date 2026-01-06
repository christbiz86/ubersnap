#!/bin/bash

echo "=== Flash Sale Attack Test ==="
echo "Creating coupon with 5 items in stock..."
curl -X POST http://localhost:8080/api/coupons \
  -H "Content-Type: application/json" \
  -d '{"name": "FLASH_SALE_TEST", "amount": 5}' \
  -w "\n"

echo -e "\nSending 50 concurrent requests..."
for i in {1..50}; do
  (
    response=$(curl -s -X POST http://localhost:8080/api/coupons/claim \
      -H "Content-Type: application/json" \
      -d "{\"user_id\": \"user_$i\", \"coupon_name\": \"FLASH_SALE_TEST\"}" \
      -w "\n%{http_code}")
    echo "Request $i: $response"
  ) &
done

wait

echo -e "\nChecking final coupon status..."
curl -s http://localhost:8080/api/coupons/FLASH_SALE_TEST | jq '.'

