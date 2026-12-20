<?php
declare(strict_types=1);

namespace Realmctl;

use InvalidArgumentException;
use RuntimeException;

/** Public error metadata only. Never include request headers or raw payloads. */
final class Problem extends RuntimeException
{
    public function __construct(
        public readonly int $status,
        public readonly string $reason,
        public readonly ?string $requestId = null,
        public readonly ?string $operationId = null,
        public readonly ?int $retryAfter = null,
    ) {
        parent::__construct("realmctl HTTP $status ($reason)");
    }
}

/** Server-side PHP 8.2+, ext-curl. The only credential accepted is an app token. */
final class Client
{
    private string $base;

    public function __construct(
        #[\SensitiveParameter] private readonly string $token,
        string $origin = 'http://127.0.0.1:8687',
        private readonly ?string $caFile = null,
    ) {
        if (!preg_match('/\A(?:rci|rca)_[A-Za-z0-9_-]{43}\z/', $token)) {
            throw new InvalidArgumentException('Expected an application key or OAuth access token');
        }
        if (!preg_match('~\A(?:https://(?:[A-Za-z0-9.-]+|\[[0-9A-Fa-f:]+\])|http://(?:127\.0\.0\.1|\[::1\]))(?::[0-9]{1,5})?/?\z~', $origin)
            || !parse_url($origin, PHP_URL_HOST)) {
            throw new InvalidArgumentException('Expected an HTTPS origin or literal loopback HTTP');
        }
        $this->base = rtrim($origin, '/') . '/api/v1';
    }

    public function __debugInfo(): array { return ['endpoint' => $this->base]; }

    public function __serialize(): array
    {
        throw new RuntimeException('Resolve the client inside the job. Never queue credentials.');
    }

    private static function id(string $value): string
    {
        if (!preg_match('/\A[A-Za-z0-9_-]{1,64}\z/', $value)) {
            throw new InvalidArgumentException('Invalid resource ID');
        }
        return $value;
    }

    private function call(string $method, string $path, ?array $body = null, ?string $etag = null, ?string $key = null): array
    {
        $ch = curl_init($this->base . $path);
        $headers = ['Authorization: Bearer ' . $this->token, 'Accept: application/json, application/problem+json'];
        $meta = [];
        $raw = '';
        curl_setopt_array($ch, [
            CURLOPT_CUSTOMREQUEST => $method,
            CURLOPT_CONNECTTIMEOUT => 6,
            CURLOPT_TIMEOUT => 70,
            CURLOPT_FOLLOWLOCATION => false,
            CURLOPT_PROXY => '',
            CURLOPT_SSL_VERIFYPEER => true,
            CURLOPT_SSL_VERIFYHOST => 2,
            CURLOPT_HEADERFUNCTION => static function ($ch, string $line) use (&$meta): int {
                $pair = explode(':', $line, 2);
                if (count($pair) === 2 && in_array(strtolower($pair[0]), ['etag', 'retry-after', 'x-request-id'], true)) {
                    $meta[strtolower($pair[0])] = trim($pair[1]);
                }
                return strlen($line);
            },
            CURLOPT_WRITEFUNCTION => static function ($ch, string $bytes) use (&$raw): int {
                if (strlen($raw) + strlen($bytes) > 8 * 1024 * 1024) {
                    return 0;
                }
                $raw .= $bytes;
                return strlen($bytes);
            },
        ]);
        if ($this->caFile !== null) {
            curl_setopt($ch, CURLOPT_CAINFO, $this->caFile);
        }
        if ($body !== null) {
            $headers[] = 'Content-Type: application/json';
            curl_setopt($ch, CURLOPT_POSTFIELDS, json_encode($body, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
        }
        if ($etag !== null) {
            if (!preg_match('/\A"[a-f0-9]{64}"\z/', $etag)) {
                throw new InvalidArgumentException('Expected a strong ETag with quotes');
            }
            $headers[] = 'If-Match: ' . $etag;
        }
        if ($key !== null) {
            if (!$etag || !preg_match('/\A[A-Za-z0-9._-]{16,100}\z/', $key)) {
                throw new InvalidArgumentException('Invalid idempotency key or missing ETag');
            }
            $headers[] = 'X-Preview-ID: ' . trim($etag, '"');
            $headers[] = 'Idempotency-Key: ' . $key;
        }
        curl_setopt($ch, CURLOPT_HTTPHEADER, $headers);
        if (curl_exec($ch) === false) {
            throw new Problem(0, 'transport_error', $meta['x-request-id'] ?? null);
        }
        $status = curl_getinfo($ch, CURLINFO_RESPONSE_CODE);
        $data = json_decode($raw, true, 64);
        if ($status < 200 || $status >= 300 || !is_array($data)) {
            $after = $meta['retry-after'] ?? '';
            throw new Problem($status, $data['code'] ?? 'invalid_response', $meta['x-request-id'] ?? null,
                $data['operation_id'] ?? null, ctype_digit($after) ? (int)$after : null);
        }
        return ['data' => $data, 'etag' => $meta['etag'] ?? null];
    }

    public function capabilities(): array { return $this->call('GET', '/capabilities')['data']; }
    public function usage(): array { return $this->call('GET', '/usage')['data']; }
    public function server(string $id): array { return $this->call('GET', '/servers/' . self::id($id))['data']; }
    public function permissions(string $id): array { return $this->call('GET', '/servers/' . self::id($id) . '/permissions')['data']; }
    public function ports(string $id): array { return $this->call('GET', '/servers/' . self::id($id) . '/ports')['data']; }
    public function checkPorts(string $id, array $query): array { return $this->call('POST', '/servers/' . self::id($id) . '/ports', $query)['data']; }
    public function operation(string $id): array { return $this->call('GET', '/operations/' . self::id($id))['data']; }
    public function path(string $id): array { return $this->call('GET', '/paths/' . self::id($id))['data']; }
    public function health(string $id): array { return $this->call('GET', '/paths/' . self::id($id) . '/health')['data']; }
    public function check(array $ids): array { return $this->call('POST', '/paths/check', ['path_ids' => array_values($ids)])['data']; }
    public function proposal(string $id): array { return $this->call('GET', '/proposals/' . self::id($id)); }
    public function cancel(string $id, string $etag): array { return $this->call('POST', '/proposals/' . self::id($id) . '/cancel', null, $etag)['data']; }

    public function page(string $resource, int $offset = 0, int $limit = 25, ?string $since = null): array
    {
        $delta = ['paths', 'paths/health', 'proposals', 'events'];
        if ((!in_array($resource, $delta, true) && ($since !== null || !in_array($resource, ['servers', 'test-points'], true)))
            || $limit < 1 || $limit > 100 || $offset < 0 || $offset > 10000000) {
            throw new InvalidArgumentException('Invalid collection or pagination');
        }
        return $this->call('GET', '/' . $resource . '?' . http_build_query(compact('offset', 'limit', 'since')))['data'];
    }

    public function preview(array $intent): array
    {
        return $this->call('POST', '/changes/preview', $intent);
    }

    /** Supply the original, durably stored key on every retry. Never auto-approve. */
    public function submit(array $intent, array $preview, string $key, bool $requestReview): array
    {
        $id = $preview['data']['preview_id'] ?? '';
        if (!$id || ($preview['etag'] ?? null) !== '"' . $id . '"'
            || (!$requestReview && ($preview['data']['can_execute'] ?? false) !== true)) {
            throw new InvalidArgumentException('Preview mismatch or explicit review required');
        }
        return $this->call('POST', $requestReview ? '/proposals' : '/changes', $intent, $preview['etag'], $key)['data'];
    }

    /** Pass the original request bytes. Deduplicate the returned event ID durably. */
    public static function verifyDelivery(
        #[\SensitiveParameter] string $secret,
        string $delivery,
        string $timestamp,
        string $signature,
        string $raw,
    ): array {
        if ($secret === '' || strlen($raw) > 65536 || !preg_match('/\A[a-f0-9]{32}\z/', $delivery)
            || !preg_match('/\A[0-9]{1,12}\z/', $timestamp) || abs(time() - (int)$timestamp) > 300
            || !hash_equals('sha256=' . hash_hmac('sha256', "$timestamp.$delivery." . $raw, $secret), $signature)) {
            throw new InvalidArgumentException('Invalid or expired delivery');
        }
        $event = json_decode($raw, true, 32, JSON_THROW_ON_ERROR);
        if (($event['id'] ?? null) !== $delivery) {
            throw new InvalidArgumentException('Mismatched event ID');
        }
        return $event;
    }
}
