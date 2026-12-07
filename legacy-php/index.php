<?php

declare(strict_types=1);

header('Content-Type: application/json; charset=utf-8');

$method = $_SERVER['REQUEST_METHOD'] ?? 'GET';
$uri = parse_url($_SERVER['REQUEST_URI'] ?? '/', PHP_URL_PATH);

if ($uri === '/health') {
    echo json_encode(['status' => 'ok', 'service' => 'legacy-php-monolith']);
    exit;
}

if ($uri === '/api/v1/orders' && $method === 'GET') {
    echo json_encode([
        'source' => 'legacy-php-monolith',
        'orders' => [
            [
                'order_id' => 'ord-2026-0001',
                'customer_id' => 'cust-991',
                'amount_cents' => 15990,
                'currency' => 'BRL',
                'status' => 'AWAITING_PAYMENT',
            ],
        ],
    ]);
    exit;
}

if ($uri === '/api/v1/orders' && $method === 'POST') {
    $raw = file_get_contents('php://input');
    $body = json_decode($raw ?: '{}', true);

    http_response_code(201);
    echo json_encode([
        'source' => 'legacy-php-monolith',
        'order_id' => 'ord-' . bin2hex(random_bytes(4)),
        'customer_id' => $body['customer_id'] ?? 'unknown',
        'amount_cents' => (int) ($body['amount_cents'] ?? 0),
        'currency' => $body['currency'] ?? 'BRL',
        'status' => 'CREATED',
    ]);
    exit;
}

http_response_code(404);
echo json_encode(['error' => 'Not Found', 'path' => $uri]);
