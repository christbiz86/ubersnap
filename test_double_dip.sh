#!/bin/bash

echo "=== Double Dip Attack Test ==="
echo "Creating coupon with 10 items in stock..."
curl -X POST http://localhost:8080/api/coupons \
  -H "Content-Type: application/json" \
  -d '{"name": "DOUBLE_DIP_TEST", "amount": 10}' \
  -w "\n"

echo -e "\nSending 10 concurrent requests from the same user..."
for i in {1..10}; do
  (
    response=$(curl -s -X POST http://localhost:8080/api/coupons/claim \
      -H "Content-Type: application/json" \
      -d '{"user_id": "user_same", "coupon_name": "DOUBLE_DIP_TEST"}' \
      -w "\n%{http_code}")
    echo "Request $i: $response"
  ) &
done

wait

echo -e "\nChecking final coupon status..."
curl -s http://localhost:8080/api/coupons/DOUBLE_DIP_TEST | jq '.'

